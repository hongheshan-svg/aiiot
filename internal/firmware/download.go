package firmware

// The download. A link names a tenant and a record, which names the device and
// the firmware; it is signed and expires. The token is in the query, which the
// request log leaves out.

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent"
	entdevice "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/device"
	entfirmware "github.com/hongheshan-svg/aiiot/internal/infra/store/ent/firmware"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/otacampaign"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/ent/otarecord"
	"github.com/hongheshan-svg/aiiot/internal/infra/store/tenancy"
)

// DownloadPath is where the gateway serves downloads.
const DownloadPath = "/firmware/download"

const (
	tokenBody = 16 + 16 + 8
	tokenMAC  = 16
	// fetchesPerAttempt bounds how often the link of one attempt is used.
	fetchesPerAttempt = 100
	// writeTimeout cuts off a reader that takes nothing.
	writeTimeout = time.Minute
	// reservation is how long a place is held for a device that was offered.
	reservation = time.Minute
)

func (s *Service) sign(body []byte) []byte {
	m := hmac.New(sha256.New, s.key)
	m.Write(body)
	return m.Sum(nil)[:tokenMAC]
}

func (s *Service) link(tenantID, recordID uuid.UUID) string {
	b := make([]byte, 0, tokenBody+tokenMAC)
	b = append(append(b, tenantID[:]...), recordID[:]...)
	b = binary.BigEndian.AppendUint64(b, uint64(s.o.Now().Add(s.o.LinkTTL).Unix()))
	b = append(b, s.sign(b)...)
	return DownloadPath + "?t=" + base64.RawURLEncoding.EncodeToString(b)
}

func (s *Service) open(token string) (tenantID, recordID uuid.UUID, ok bool) {
	b, err := base64.RawURLEncoding.Strict().DecodeString(token)
	if err != nil || s.key == nil || len(b) != tokenBody+tokenMAC || !hmac.Equal(b[tokenBody:], s.sign(b[:tokenBody])) {
		return uuid.Nil, uuid.Nil, false
	}
	if s.o.Now().Unix() > int64(binary.BigEndian.Uint64(b[32:])) {
		return uuid.Nil, uuid.Nil, false
	}
	return uuid.UUID(b[:16]), uuid.UUID(b[16:32]), true
}

func slotKey(device, firmware uuid.UUID) string { return device.String() + "/" + firmware.String() }

// reserve holds a place for a download that is about to be asked for.
func (s *Service) reserve(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for k, until := range s.reserved {
		if now.After(until) {
			delete(s.reserved, k)
		}
	}
	if _, held := s.reserved[key]; !held && len(s.active)+len(s.reserved) >= s.o.MaxDownloads {
		return false
	}
	s.reserved[key] = now.Add(reservation)
	return true
}

// acquire takes the place of a download. One device has one at a time.
func (s *Service) acquire(key string) (release func(), status int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.active[key] {
		return nil, http.StatusTooManyRequests
	}
	delete(s.reserved, key)
	if len(s.active) >= s.o.MaxDownloads {
		return nil, http.StatusServiceUnavailable
	}
	s.active[key] = true
	return func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.active, key)
	}, http.StatusOK
}

// fetchable returns the record behind a link while its file may still be had:
// an upgrade under way, of a released firmware, for an active device.
func (s *Service) fetchable(ctx context.Context, id uuid.UUID) (*ent.OTARecord, error) {
	c := s.store.Client(ctx)
	r, err := c.OTARecord.Query().Where(otarecord.ID(id), otarecord.Open(true),
		otarecord.StatusIn(otarecord.StatusOffered, otarecord.StatusDownloading),
		otarecord.HasFirmwareWith(entfirmware.StatusEQ(entfirmware.StatusReleased))).
		WithFirmware().WithCampaign().Only(ctx)
	if ent.IsNotFound(err) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	ok, err := c.Device.Query().Where(entdevice.ID(r.DeviceID), entdevice.StatusEQ(entdevice.StatusActive),
		entdevice.ParentIDIsNil()).Exist(ctx)
	if err == nil && !ok {
		err = ErrNotFound
	}
	return r, err
}

// takeBack undoes an offer that a paused or closed campaign no longer stands
// for, unless the file was had: it was no attempt.
func (s *Service) takeBack(ctx context.Context, r *ent.OTARecord) error {
	u := s.store.Client(ctx).OTARecord.Update().Where(otarecord.ID(r.ID), otarecord.Open(true),
		otarecord.StatusIn(otarecord.StatusOffered, otarecord.StatusDownloading), otarecord.Attempts(r.Attempts),
		otarecord.FetchedAtIsNil())
	if r.Edges.Campaign != nil && r.Edges.Campaign.Status == otacampaign.StatusDone {
		u.SetStatus(otarecord.StatusCancelled).SetOpen(false).SetError(codeEnded).SetFinishedAt(s.now())
	} else {
		u.SetStatus(otarecord.StatusPending).AddAttempts(-1).ClearOfferedAt().ClearRestartedAt()
	}
	return u.Exec(ctx)
}

// sent keeps how much of the file has gone out from its beginning, so that a
// download in parts counts as whole only when nothing of it is missing.
func sentKey(r *ent.OTARecord) string {
	return "firmware:sent:" + r.ID.String() + ":" + strconv.Itoa(r.Attempts)
}

func (s *Service) sent(ctx context.Context, r *ent.OTARecord) int64 {
	if s.kv == nil {
		return 0
	}
	b, err := s.kv.Get(ctx, sentKey(r))
	if err != nil {
		return 0
	}
	n, _ := strconv.ParseInt(string(b), 10, 64)
	return n
}

// byteRange reads a Range header of one range. ok is false for none that can be
// served as such, which is answered with the whole file.
func byteRange(header string, size int64) (from, to int64, ok bool) {
	spec, found := strings.CutPrefix(header, "bytes=")
	first, last, dash := strings.Cut(spec, "-")
	if !found || !dash {
		return 0, 0, false
	}
	from, err := strconv.ParseInt(first, 10, 64)
	if err != nil || from < 0 || from >= size {
		return 0, 0, false
	}
	to = size - 1
	if last != "" {
		n, err := strconv.ParseInt(last, 10, 64)
		if err != nil || n < from {
			return 0, 0, false
		}
		to = min(to, n)
	}
	return from, to, true
}

// ServeHTTP serves a download. A link that is wrong, expired or no longer good
// is answered with 404, whatever the reason.
func (s *Service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	refuse := func(status int) {
		if status == http.StatusServiceUnavailable || status == http.StatusTooManyRequests {
			w.Header().Set("Retry-After", "60")
		}
		http.Error(w, http.StatusText(status), status)
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		refuse(http.StatusMethodNotAllowed)
		return
	}
	tenantID, recordID, ok := s.open(r.URL.Query().Get("t"))
	if !ok || s.blob == nil {
		refuse(http.StatusNotFound)
		return
	}
	ctx, done := context.WithTimeout(tenancy.WithTenant(r.Context(), tenantID), s.o.DownloadTimeout)
	defer done()
	rec, err := s.fetchable(ctx, recordID)
	if errors.Is(err, ErrNotFound) {
		refuse(http.StatusNotFound)
		return
	}
	if err != nil {
		s.o.Log.Error("firmware download", "error", err)
		refuse(http.StatusInternalServerError)
		return
	}
	offering, err := s.offering(ctx, s.store.Client(ctx), rec)
	if err == nil && !offering {
		// Nothing new is begun for a campaign that is not running now.
		if err = s.takeBack(ctx, rec); err == nil {
			refuse(http.StatusNotFound)
			return
		}
	}
	if err != nil {
		s.o.Log.Error("firmware download", "error", err)
		refuse(http.StatusInternalServerError)
		return
	}
	f := rec.Edges.Firmware
	release, status := s.acquire(slotKey(rec.DeviceID, rec.FirmwareID))
	if status != http.StatusOK {
		refuse(status)
		return
	}
	defer release()
	if s.kv != nil {
		key := "firmware:fetch:" + rec.ID.String() + ":" + strconv.Itoa(rec.Attempts)
		n, err := s.counts.Incr(ctx, key, 1, s.o.LinkTTL)
		if err != nil {
			s.o.Log.Error("firmware download: count", "error", err)
			refuse(http.StatusInternalServerError)
			return
		}
		if n > fetchesPerAttempt {
			refuse(http.StatusTooManyRequests)
			return
		}
	}
	body, info, err := s.blob.Get(ctx, f.BlobKey)
	if err != nil || info.Size != f.Size {
		if err == nil {
			_ = body.Close()
		}
		s.o.Log.Error("firmware file is missing or damaged", "firmware", f.ID.String(), "error", err)
		refuse(http.StatusInternalServerError)
		return
	}
	defer body.Close()

	from, length, code := int64(0), f.Size, http.StatusOK
	if seeker, can := body.(io.Seeker); can {
		w.Header().Set("Accept-Ranges", "bytes")
		if first, last, ok := byteRange(r.Header.Get("Range"), f.Size); ok {
			if _, err := seeker.Seek(first, io.SeekStart); err == nil {
				from, length, code = first, last-first+1, http.StatusPartialContent
				w.Header().Set("Content-Range", "bytes "+strconv.FormatInt(first, 10)+"-"+
					strconv.FormatInt(last, 10)+"/"+strconv.FormatInt(f.Size, 10))
			}
		}
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Length", strconv.FormatInt(length, 10))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("ETag", `"`+f.Sha256+`"`)
	if r.Method == http.MethodHead {
		w.WriteHeader(code)
		return
	}
	if from == 0 {
		// Only from the offered state: a later part of the same download says
		// nothing new.
		err := s.store.Client(ctx).OTARecord.Update().
			Where(otarecord.ID(rec.ID), otarecord.StatusEQ(otarecord.StatusOffered)).
			SetStatus(otarecord.StatusDownloading).Exec(ctx)
		if err != nil {
			s.o.Log.Error("firmware download: record", "error", err)
			refuse(http.StatusInternalServerError)
			return
		}
	}
	w.WriteHeader(code)
	mark := s.sent(ctx, rec)
	// Recorded before the last byte goes, so that a device that restarts on
	// receiving it finds it known.
	var last func()
	if from <= mark && from+length == f.Size {
		last = func() {
			err := s.store.Client(ctx).OTARecord.Update().Where(otarecord.ID(rec.ID), otarecord.Open(true),
				otarecord.Attempts(rec.Attempts),
				// Not once the attempt has ended: the device may have given up on
				// what it got while the rest was still going out.
				otarecord.StatusIn(otarecord.StatusOffered, otarecord.StatusDownloading)).SetStatus(otarecord.StatusDownloading).SetFetchedAt(s.now()).Exec(ctx)
			if err != nil {
				s.o.Log.Error("firmware download: record", "error", err)
			}
		}
	}
	n := s.stream(ctx, w, io.LimitReader(body, length), length, recordID, last)
	if s.kv != nil && from <= mark && from+n > mark {
		// The request may be over: the device has what it asked for.
		kept, done := background(ctx)
		defer done()
		if err := s.kv.Set(kept, sentKey(rec), []byte(strconv.FormatInt(from+n, 10)), s.o.LinkTTL); err != nil {
			s.o.Log.Warn("firmware download: progress", "error", err)
		}
	}
}

// stream copies the length bytes of body, and stops when the offer is no
// longer good: a withdrawn firmware is not finished. A pause of its campaign
// does not stop a download that has begun. last is called before the last byte
// goes out. It returns how many bytes went.
func (s *Service) stream(ctx context.Context, w http.ResponseWriter, body io.Reader, length int64, recordID uuid.UUID,
	last func()) (sent int64) {
	out := http.NewResponseController(w)
	// Best effort: not every writer has deadlines.
	defer func() { _ = out.SetWriteDeadline(time.Time{}) }()
	buf := make([]byte, 32<<10)
	checked := time.Now()
	write := func(b []byte) bool {
		if len(b) == 0 {
			return true
		}
		_ = out.SetWriteDeadline(time.Now().Add(writeTimeout))
		n, err := w.Write(b)
		sent += int64(n)
		return err == nil
	}
	for {
		if time.Since(checked) >= s.recheck {
			if _, err := s.fetchable(ctx, recordID); err != nil {
				return sent
			}
			checked = time.Now()
		}
		n, err := body.Read(buf)
		if n > 0 {
			chunk := buf[:n]
			if last != nil && sent+int64(n) == length {
				// A connection that is gone shows before the end is claimed.
				if !write(chunk[:n-1]) || out.Flush() != nil {
					return sent
				}
				last()
				chunk = chunk[n-1:]
			}
			if !write(chunk) {
				return sent
			}
		}
		if err != nil || ctx.Err() != nil {
			return sent
		}
	}
}

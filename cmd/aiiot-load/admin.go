package main

// Setting up what the simulated devices are, through the admin API, as an
// operator would.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

type admin struct {
	base            string // the server's address, without the API path
	user, password  string
	http            *http.Client
	mu              sync.Mutex
	token           string
	tokenObtainedAt time.Time
}

// tokenAge is after how long to sign in again: access tokens are short-lived.
const tokenAge = 5 * time.Minute

func (a *admin) signIn(ctx context.Context) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.token != "" && time.Since(a.tokenObtainedAt) < tokenAge {
		return a.token, nil
	}
	var out struct {
		AccessToken string `json:"access_token"`
	}
	if err := a.do(ctx, "", http.MethodPost, "/auth/login",
		map[string]any{"username": a.user, "password": a.password}, &out); err != nil {
		return "", fmt.Errorf("sign in: %w", err)
	}
	a.token, a.tokenObtainedAt = out.AccessToken, time.Now()
	return a.token, nil
}

// statusError is an answer that was not a success.
type statusError struct {
	status int
	body   string
}

func (e statusError) Error() string { return fmt.Sprintf("HTTP %d: %s", e.status, e.body) }

func (a *admin) do(ctx context.Context, token, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, a.base+"/api/admin/v1"+path, body)
	if err != nil {
		return err
	}
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	req.Header.Set("Idempotency-Key", "load-"+uuid.NewString())
	res, err := a.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return err
	}
	if res.StatusCode >= 300 {
		return statusError{res.StatusCode, strings.TrimSpace(string(raw))}
	}
	if out == nil || len(raw) == 0 {
		return nil
	}
	return json.Unmarshal(raw, out)
}

func (a *admin) call(ctx context.Context, method, path string, in, out any) error {
	token, err := a.signIn(ctx)
	if err != nil {
		return err
	}
	return a.do(ctx, token, method, path, in, out)
}

type row struct {
	ID       string `json:"id"`
	Key      string `json:"key"`
	DevKey   string `json:"device_key"`
	Category string `json:"category"`
}

// product returns the product of this key, creating it from spec if there is none.
func (a *admin) product(ctx context.Context, key string, spec map[string]any) (row, error) {
	var list struct {
		Items []row `json:"items"`
	}
	if err := a.call(ctx, http.MethodGet, "/products?limit=100", nil, &list); err != nil {
		return row{}, err
	}
	for _, p := range list.Items {
		if p.Key == key {
			return p, nil
		}
	}
	spec["key"] = key
	var p row
	err := a.call(ctx, http.MethodPost, "/products", spec, &p)
	return p, err
}

// device enters a device, and finds it if an earlier run has.
func (a *admin) device(ctx context.Context, spec map[string]any) (string, error) {
	var d row
	err := a.call(ctx, http.MethodPost, "/devices", spec, &d)
	var status statusError
	if errors.As(err, &status) && status.status == http.StatusConflict {
		var list struct {
			Items []row `json:"items"`
		}
		key, _ := spec["device_key"].(string)
		if err := a.call(ctx, http.MethodGet, "/devices?q="+url.QueryEscape(key), nil, &list); err != nil {
			return "", err
		}
		for _, d := range list.Items {
			if strings.EqualFold(d.DevKey, key) {
				return d.ID, nil
			}
		}
		return "", fmt.Errorf("device %s exists but cannot be found", key)
	}
	return d.ID, err
}

// each runs fn for 0..n-1, a few at a time, and returns the first error.
func each(ctx context.Context, n, at int, fn func(ctx context.Context, i int) error) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	var wg sync.WaitGroup
	slots := make(chan struct{}, at)
	for i := range n {
		select {
		case slots <- struct{}{}:
		case <-ctx.Done():
			wg.Wait()
			return context.Cause(ctx)
		}
		wg.Go(func() {
			defer func() { <-slots }()
			if err := fn(ctx, i); err != nil {
				cancel(err)
			}
		})
	}
	wg.Wait()
	if err := context.Cause(ctx); err != nil && !errors.Is(err, context.Canceled) {
		return err
	}
	return nil
}

const meterModel = `{"properties":[
 {"id":"voltage","type":"float","access":"r","unit":"V"},
 {"id":"energy","type":"int","access":"r","unit":"Wh"},
 {"id":"setpoint","type":"float","access":"rw","min":0,"max":100},
 {"id":"relay","type":"bool","access":"rw"}]}`

// meterTable polls four points every interval.
func meterTable(interval time.Duration) string {
	return fmt.Sprintf(`{"points":[
 {"id":"voltage","function":3,"address":0,"type":"uint16","scale":0.1},
 {"id":"energy","function":3,"address":2,"type":"uint32"},
 {"id":"setpoint","function":3,"address":10,"type":"uint16","scale":0.1,"access":"rw","min":0,"max":100},
 {"id":"relay","function":1,"address":0,"type":"bool","access":"rw"}],
 "poll_groups":[{"name":"main","interval":%q,"points":["voltage","energy","setpoint","relay"]}]}`, interval.String())
}

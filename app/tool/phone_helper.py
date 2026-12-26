"""The Mac side of the on-device suite (see phone.sh, which runs it).

Serves, on loopback only, what the test on the phone cannot know by itself
(the development SMS code, the activation code of a simulated toy, what the
toy was told to do), takes the screenshots, presses the back key, and starts
and restarts the app under test until the test says it is done.

Standard library only.
"""

import argparse
import json
import re
import struct
import subprocess
import sys
import threading
import time
import zlib
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from urllib.parse import parse_qs, urlparse

PACKAGE = "com.example.aiiot.aiiot_app"
ACTIVITY = PACKAGE + "/.MainActivity"


class Run:
    def __init__(self, args):
        self.args = args
        self.lock = threading.Lock()
        self.phase = 1
        self.restart = False
        self.done = None
        self.flows = []
        self.expected = []
        self.toys = {}
        self.shots = 0
        self.order = []
        self.seen = time.monotonic()

    # The phone.

    def adb(self, *command, **options):
        options.setdefault("timeout", 60)
        return subprocess.run(
            ["adb", "-s", self.args.serial, *command],
            capture_output=True,
            **options,
        )

    def shell(self, *command):
        return self.adb("shell", *command).stdout.decode("utf-8", "replace").strip()

    def in_front(self):
        focus = self.shell("dumpsys window | grep -E 'mCurrentFocus'")
        return PACKAGE in focus, focus

    def screenshot(self, screen, variant, top):
        """Saves the screen without the status bar, which other apps write to.

        Files are numbered in the order the screens were first seen.
        """
        if screen not in self.order:
            self.order.append(screen)
        name = f"{self.order.index(screen) + 1:02d}-{screen}.{variant}.png"
        front, focus = self.in_front()
        if not front:
            print(f"  no screenshot {name}: the app is not in front ({focus})")
            return False
        raw = self.adb("exec-out", "screencap").stdout
        if len(raw) < 16:
            # Some keyboards for passwords forbid capturing the screen.
            print(f"  no screenshot {name}: the phone refused it")
            return False
        width, height = struct.unpack_from("<II", raw)
        header = len(raw) - width * height * 4
        if header not in (12, 16):
            print(f"  no screenshot {name}: unexpected screen format")
            return False
        rows = bytearray()
        for y in range(min(max(top, 0), height - 1), height):
            start = header + y * width * 4
            pixels = raw[start : start + width * 4]
            line = bytearray(width * 3)
            line[0::3] = pixels[0::4]
            line[1::3] = pixels[1::4]
            line[2::3] = pixels[2::4]
            rows += b"\0" + line

        def chunk(kind, data):
            body = kind + data
            return struct.pack(">I", len(data)) + body + struct.pack(">I", zlib.crc32(body))

        size = struct.pack(">IIBBBBB", width, len(rows) // (width * 3 + 1), 8, 2, 0, 0, 0)
        (self.args.shots / name).write_bytes(
            b"\x89PNG\r\n\x1a\n"
            + chunk(b"IHDR", size)
            + chunk(b"IDAT", zlib.compress(bytes(rows), 4))
            + chunk(b"IEND", b"")
        )
        self.shots += 1
        return True

    # The simulated toys.

    def start_toy(self, product, mac, turns, wake=None):
        self.stop_toy(mac)
        key = self.args.open_product if product == "open" else self.args.closed_product
        process = subprocess.Popen(
            [
                str(self.args.sim),
                "--ota-url", f"{self.args.base}/d/{key}/xiaozhi/ota/",
                "--mac", mac,
                "--lang", "zh-CN",
                "--turns", str(turns),
                "--expect", "stt,llm,tts,audio" if turns else "",
                "--activation-timeout", "10m",
                "--linger", "30m",
                "--json",
                # Wakes with this word, sending its sound, before the first turn.
                *(["--wake-word", wake] if wake else []),
            ],
            stdout=subprocess.PIPE,
            stderr=(self.args.run / f"toy-{mac.replace(':', '')}.log").open("a"),
            text=True,
        )
        with (self.args.run / "pids").open("a") as pids:
            pids.write(f"{process.pid}\n")
        toy = {"process": process, "events": []}
        self.toys[mac] = toy

        def read():
            for line in process.stdout:
                try:
                    toy["events"].append(json.loads(line))
                except ValueError:
                    pass

        threading.Thread(target=read, daemon=True).start()

    def stop_toy(self, mac):
        toy = self.toys.pop(mac, None)
        if toy:
            toy["process"].terminate()
            try:
                toy["process"].wait(10)
            except subprocess.TimeoutExpired:
                toy["process"].kill()

    def toy_state(self, mac):
        toy = self.toys.get(mac)
        if not toy:
            return {"running": False}
        code, turns, calls = None, 0, []
        for event in list(toy["events"]):
            if event.get("type") == "activation" and event.get("state") == "code":
                code = event.get("detail", {}).get("code")
            if event.get("type") == "result" and event.get("state") == "turn":
                turns += 1
            if event.get("type") == "mcp" and event.get("dir") == "recv":
                payload = (event.get("message") or {}).get("payload") or {}
                if payload.get("method") == "tools/call":
                    calls.append(payload.get("params"))
        return {
            "running": toy["process"].poll() is None,
            "code": code,
            "turns": turns,
            "calls": calls,
        }

    def sms_code(self, phone):
        outbox = self.args.run / "data" / "dev-outbox.jsonl"
        if not outbox.exists():
            return None
        lines = [l for l in outbox.read_text().splitlines() if phone in l]
        codes = re.findall(r"(?<!\d)\d{6}(?!\d)", lines[-1].replace(phone, "")) if lines else []
        return codes[-1] if codes else None


def handler(run):
    class Handler(BaseHTTPRequestHandler):
        def log_message(self, *_):
            pass

        def do_POST(self):
            try:
                self.post()
            except Exception as error:  # the test must always get an answer
                print(f"  helper: {self.path}: {error!r}")
                self.reply({}, 500)

        def post(self):
            url = urlparse(self.path)
            length = int(self.headers.get("content-length") or 0)
            body = json.loads(self.rfile.read(length) or b"{}")
            run.seen = time.monotonic()
            answer = {}
            with run.lock:
                if url.path == "/toy/start":
                    run.start_toy(body["product"], body["mac"], body["turns"], body.get("wake"))
                elif url.path == "/toy/stop":
                    run.stop_toy(body["mac"])
                elif url.path == "/shot":
                    answer = {"saved": run.screenshot(body["screen"], body["variant"], body["top"])}
                elif url.path == "/back":
                    front, _ = run.in_front()
                    if front:
                        run.shell("input", "keyevent", "KEYCODE_BACK")
                    answer = {"pressed": front}
                elif url.path == "/flow":
                    run.flows.append(body)
                    mark = "ok  " if body["ok"] else "FAIL"
                    print(f"  {mark} {body['name']} ({body['seconds']:.0f} s)")
                    for line in body.get("errors", []):
                        print(f"       {line}")
                elif url.path == "/expected":
                    run.expected.append(body["reason"])
                    print(f"  EXPECTED FAILURE: {body['reason']}")
                elif url.path == "/log":
                    print(f"  . {body['line']}")
                elif url.path == "/restart":
                    run.phase += 1
                    run.restart = True
                elif url.path == "/done":
                    run.done = body
            self.reply(answer)

        def do_GET(self):
            url = urlparse(self.path)
            query = {k: v[0] for k, v in parse_qs(url.query).items()}
            run.seen = time.monotonic()
            with run.lock:
                if url.path == "/phase":
                    answer = {"phase": run.phase}
                elif url.path == "/sms-code":
                    answer = {"code": run.sms_code("+" + query["phone"].lstrip("+ "))}
                elif url.path == "/toy":
                    answer = run.toy_state(query["mac"])
                else:
                    return self.reply({}, 404)
            self.reply(answer)

        def reply(self, answer, status=200):
            data = json.dumps(answer).encode()
            self.send_response(status)
            self.send_header("content-type", "application/json")
            self.send_header("content-length", str(len(data)))
            self.end_headers()
            self.wfile.write(data)

    return Handler


def launch(run, number):
    """Starts the app and follows its log. Returns the process id and follower."""
    run.shell("input", "keyevent", "KEYCODE_WAKEUP")
    run.shell("am", "start", "-W", "-n", ACTIVITY)
    pid = ""
    for _ in range(50):
        pid = run.shell("pidof", PACKAGE)
        if pid:
            break
        time.sleep(0.2)
    if not pid:
        raise SystemExit("the app did not start")
    log = (run.args.run / f"logcat-{number}.txt").open("wb")
    follower = subprocess.Popen(
        ["adb", "-s", run.args.serial, "logcat", "--pid", pid.split()[0], "-v", "time"],
        stdout=log,
        stderr=subprocess.STDOUT,
    )
    with (run.args.run / "pids").open("a") as pids:
        pids.write(f"{follower.pid}\n")
    return pid.split()[0], follower


def app_log(run):
    """The lines of the app's own log that say something went wrong."""
    lines = []
    for path in sorted(run.args.run.glob("logcat-*.txt")):
        for line in path.read_text("utf-8", "replace").splitlines():
            if re.search(r"[EF]/|Exception|I/flutter", line):
                lines.append(line)
    return lines[-60:]


def main():
    sys.stdout.reconfigure(line_buffering=True)
    parser = argparse.ArgumentParser()
    for name in ("serial", "base", "open-product", "closed-product"):
        parser.add_argument("--" + name, required=True)
    for name in ("apk", "sim", "run", "shots"):
        parser.add_argument("--" + name, required=True, type=Path)
    parser.add_argument("--port", required=True, type=int)
    parser.add_argument("--timeout", type=int, default=1600)
    args = parser.parse_args()
    args.shots.mkdir(parents=True, exist_ok=True)
    for old in args.shots.glob("[0-9][0-9]-*.png"):
        old.unlink()

    run = Run(args)
    server = ThreadingHTTPServer(("127.0.0.1", args.port), handler(run))
    threading.Thread(target=server.serve_forever, daemon=True).start()

    follower = None
    failure = None
    try:
        print("== install")
        try:
            installed = run.adb("install", "-r", "-t", str(args.apk), timeout=240)
        except subprocess.TimeoutExpired:
            raise SystemExit(
                "the installation did not finish: the phone is probably asking to confirm it"
            )
        if installed.returncode or b"Success" not in installed.stdout:
            raise SystemExit(
                "installation failed: " + (installed.stdout + installed.stderr).decode()
            )
        print("== run on the phone")
        run.shell("am", "force-stop", PACKAGE)
        launches = 1
        pid, follower = launch(run, launches)
        end = time.monotonic() + args.timeout
        run.seen = time.monotonic()
        while run.done is None:
            time.sleep(0.5)
            if time.monotonic() > end:
                failure = f"not done after {args.timeout} s"
            elif time.monotonic() - run.seen > 120:
                failure = "nothing heard from the test for 120 s"
            elif run.restart:
                run.restart = False
                follower.terminate()
                print("  . stopping the app and starting it again")
                run.shell("am", "force-stop", PACKAGE)
                launches += 1
                pid, follower = launch(run, launches)
                run.seen = time.monotonic()
                continue
            elif run.shell("pidof", PACKAGE).split()[:1] != [pid] and run.done is None:
                time.sleep(1)
                if run.done is None and not run.restart:
                    failure = "the app stopped by itself"
            if failure:
                front, focus = run.in_front()
                if not front:
                    failure += f"; another window is in front: {focus}"
                break
    finally:
        for mac in list(run.toys):
            run.stop_toy(mac)
        run.shell("am", "force-stop", PACKAGE)
        if follower:
            follower.terminate()
        server.shutdown()

    failed = [f["name"] for f in run.flows if not f["ok"]]
    if failure or failed:
        print("== log of the app")
        for line in app_log(run):
            print(line)
    print("== summary")
    print(f"flows passed: {len(run.flows) - len(failed)}, failed: {len(failed)}")
    for name in failed:
        print(f"  failed: {name}")
    for reason in run.expected:
        print(f"  expected failure: {reason}")
    print(f"screenshots: {run.shots} in {args.shots}")
    if failure:
        print(f"the run did not finish: {failure}")
    return 1 if failure or failed or not run.flows else 0


if __name__ == "__main__":
    sys.exit(main())

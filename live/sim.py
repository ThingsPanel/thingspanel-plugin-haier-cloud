#!/usr/bin/env python3
"""Haier authorized-session read-only fixture; Python 3 standard library only."""
import argparse
import hashlib
import json
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

TOKEN = "sim-authorized-session"
APP_ID = "sim-haier-app"
APP_KEY = "sim-public-fixture-key"
CLIENT_ID = "sim-client"


class Handler(BaseHTTPRequestHandler):
    def log_message(self, *_):
        pass  # Never print session headers or response details.

    def reply(self, status, body):
        raw = json.dumps(body, separators=(",", ":")).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(raw)))
        self.end_headers()
        self.wfile.write(raw)

    def do_GET(self):
        self.handle_read()

    def do_POST(self):
        self.handle_read()

    def handle_read(self):
        self.connection.settimeout(5)
        try:
            n = int(self.headers.get("Content-Length", "0"))
            if n < 0 or n > 8192:
                return self.reply(413, {"retCode": "400"})
            body = self.rfile.read(n)
            timestamp = self.headers.get("timestamp", "")
            sequence = self.headers.get("sequenceId", "")
            sign = hashlib.sha256((self.path + body.decode("ascii") + APP_ID + APP_KEY + timestamp).encode()).hexdigest()
            valid = (self.headers.get("accessToken") == TOKEN
                     and self.headers.get("appId") == APP_ID
                     and self.headers.get("appKey") == APP_KEY
                     and self.headers.get("clientId") == CLIENT_ID
                     and self.headers.get("sign") == sign
                     and timestamp.isdigit()
                     and len(sequence) == 20 and sequence.isdigit())
            if not valid:
                return self.reply(401, {"retCode": "43005"})
            if self.command == "GET" and self.path == "/uds/v1/protected/deviceinfos" and not body:
                return self.reply(200, {"retCode": "00000", "deviceinfos": [
                    {"deviceId": "ac-001", "deviceName": "实验空调", "deviceType": "air-conditioner", "online": True}]})
            if self.command == "POST" and self.path == "/shadow/v1/devdigitalmodels":
                if json.loads(body) != {"deviceInfoList": [{"deviceId": "ac-001"}]}:
                    return self.reply(400, {"retCode": "400"})
                attrs = [{"name": name, "readable": True, "writable": False, "value": value}
                         for name, value in {"indoorTemperature": "25.5", "targetTemperature": "26",
                                             "operationMode": "1", "windSpeed": "3", "onOffStatus": "true"}.items()]
                model = json.dumps({"attributes": attrs}, separators=(",", ":"))
                return self.reply(200, {"retCode": "00000", "detailInfo": {"ac-001": model}})
            return self.reply(404, {"retCode": "404"})
        except (ValueError, UnicodeError, OSError):
            self.reply(400, {"retCode": "400"})


if __name__ == "__main__":
    parser = argparse.ArgumentParser()
    parser.add_argument("--port", type=int, default=8080)
    args = parser.parse_args()
    server = ThreadingHTTPServer(("0.0.0.0", args.port), Handler)
    print("sim-haier-cloud fixture listening on 0.0.0.0:%d" % server.server_port, flush=True)
    server.serve_forever()

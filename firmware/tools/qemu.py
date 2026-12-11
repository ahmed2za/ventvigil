"""Run the firmware in QEMU against a running VentVigil stack.

Registers the simulated board, gets it an enrolment code, writes a flash image
and starts QEMU. Run it inside the ESP-IDF container; see firmware/README.md.
"""

import csv
import json
import os
import subprocess
import sys
import urllib.error
import urllib.request

API = os.environ.get("VENTVIGIL_API", "http://backend:8080")
BROKER = os.environ.get("VENTVIGIL_BROKER", "mqtts://mosquitto:8883")
BUILD = sys.argv[1]
DEVICE = "vv-000000000000"  # QEMU's chip has an empty MAC
ROOM = "qemu"


def post(path, body=None, token=None, ok=(201,)):
    headers = {"Content-Type": "application/json"}
    if token:
        headers["Authorization"] = "Bearer " + token
    request = urllib.request.Request(API + path, json.dumps(body).encode() if body else b"", headers, method="POST")
    try:
        with urllib.request.urlopen(request, timeout=10) as response:
            return json.load(response)
    except urllib.error.HTTPError as error:
        if error.code in ok:
            return {}
        raise SystemExit(f"POST {path}: {error.code}") from error


def main():
    token = post(
        "/api/v1/sessions",
        {"email": os.environ["VENTVIGIL_OWNER_EMAIL"], "password": os.environ["VENTVIGIL_OWNER_PASSWORD"]},
    )["token"]
    post("/api/v1/rooms", {"id": ROOM, "name": "Workshop"}, token, ok=(409,))
    post("/api/v1/devices", {"id": DEVICE, "room": ROOM}, token, ok=(409,))
    code = post(f"/api/v1/devices/{DEVICE}/enrolment", None, token)["code"]

    setup, nvs, flash = (os.path.join(BUILD, name) for name in ("setup.csv", "setup.bin", "qemu.bin"))
    with open(setup, "w", newline="", encoding="utf-8") as file:
        rows = csv.writer(file)
        rows.writerow(["key", "type", "encoding", "value"])
        rows.writerow(["ventvigil", "namespace", "", ""])
        for key, value in {"api": API, "broker": BROKER, "code": code}.items():
            rows.writerow([key, "data", "string", value])
    generator = os.path.join(
        os.environ["IDF_PATH"], "components/nvs_flash/nvs_partition_generator/nvs_partition_gen.py"
    )
    subprocess.run([sys.executable, generator, "generate", setup, nvs, "0x6000"], check=True)
    subprocess.run(
        [sys.executable, "-m", "esptool", "--chip", "esp32", "merge-bin", "--pad-to-size", "4MB", "-o", flash,
         "@flash_args", "0x9000", os.path.abspath(nvs)],
        cwd=BUILD, check=True,
    )
    sys.stdout.flush()
    # QEMU does not clear the chip's timer when the firmware restarts, and the
    # next boot crashes. So a restart ends QEMU, and this starts it again.
    while True:
        subprocess.run([
            "qemu-system-xtensa", "-nographic", "-no-reboot", "-M", "esp32", "-m", "4M",
            "-drive", f"file={flash},if=mtd,format=raw",
            "-global", "driver=timer.esp32.timg,property=wdt_disable,value=true",
            "-nic", "user,model=open_eth",
        ], check=True, stdin=subprocess.DEVNULL)


main()

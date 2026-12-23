"""Synthetic files and loopback-only feeds for scripts/transfers.py.

Runs inside the disposable SABnzbd image. No external peers or news service.
"""
import hashlib
import os
from pathlib import Path
import random
import socketserver
import struct
import subprocess
import threading
import time
import xml.etree.ElementTree as ET
import zlib

import sabctools

ROOT = Path("/tmp/feeds")
SUSTAINED = os.environ.get("DISKBEACON_SUSTAINED") == "yes"
PIECE = 256 * 1024
TORRENTS = {}
ARTICLES = {}


def generate(name, content):
    (ROOT / (name + ".sha256")).write_text(hashlib.sha256(content).hexdigest())


def make_torrent(name, count):
    payload = random.Random(name).randbytes(PIECE * count - 317)
    generate(name, payload)
    if name == "alone.bin":
        # One valid and one damaged piece, then an incomplete tail. Only
        # qBittorrent should decide which existing bytes can be reused.
        partial = (Path("/stage") if Path("/stage/marker").exists() else Path("/pool/data"))
        with (partial / name).open("xb") as f:
            f.write(payload[:PIECE] + bytes(PIECE))
    pieces = b"".join(hashlib.sha1(payload[i:i+PIECE]).digest()
                      for i in range(0, len(payload), PIECE))
    info = (f"d6:lengthi{len(payload)}e4:name{len(name)}:{name}"
            f"12:piece lengthi{PIECE}e6:pieces{len(pieces)}:").encode() + pieces + b"7:privatei1ee"
    TORRENTS[hashlib.sha1(info).digest()] = (name, payload, count)
    (ROOT / (name + ".torrent")).write_bytes(b"d4:info" + info + b"e")


class Peer(socketserver.StreamRequestHandler):
    """Serve only requests for the two generated v1 torrents."""
    def handle(self):
        self.connection.settimeout(45)
        hello = self.rfile.read(68)
        if hello[:20] != b"\x13BitTorrent protocol" or hello[28:48] not in TORRENTS:
            return
        name, body, count = TORRENTS[hello[28:48]]
        self.wfile.write(hello[:20] + bytes(8) + hello[28:48] + b"-DB0001-012345678901")

        def send(message):
            self.wfile.write(struct.pack(">I", len(message)) + message)

        send(b"\x05" + b"\xff" * (count // 8))
        send(b"\x01")
        while raw := self.rfile.read(4):
            length, = struct.unpack(">I", raw)
            if length > 65536:
                return
            msg = self.rfile.read(length)
            if len(msg) != 13 or msg[0] != 6:
                continue
            piece, start, size = struct.unpack(">III", msg[1:])
            offset = piece * PIECE + start
            if size > 16384 or offset + size > len(body):
                return
            time.sleep(.015 if SUSTAINED else .005)
            send(b"\x07" + msg[1:9] + body[offset:offset+size])
            (ROOT / (name + ".sent")).touch()


def make_news(name, archive=False, gaps=0):
    work = ROOT / name
    work.mkdir()
    original = random.Random(name).randbytes((48 if SUSTAINED else 3) * 1024 * 1024 + 179)
    if archive:
        original += b"synthetic data\n" * 650000
    generate(name, original)
    filename = name + ".bin"
    (work / filename).write_bytes(original)
    if archive:
        filename = name + ".7z"
        subprocess.run(["7zz", "a", "-mx=1", "-mmt=1", filename, name + ".bin"],
                       cwd=work, stdout=subprocess.DEVNULL, check=True, timeout=30)
    if gaps:
        subprocess.run(["par2", "create", "-t1", "-s65536", "-c12", "-n1", name + ".par2", filename],
                       cwd=work, stdout=subprocess.DEVNULL, check=True, timeout=30)
    tree = ET.Element("nzb", xmlns="http://www.newzbin.com/DTD/2003/nzb")
    for path in [work / filename, *sorted(work.glob("*.par2"))]:
        data = path.read_bytes()
        count = (len(data) + PIECE - 1) // PIECE
        item = ET.SubElement(tree, "file", poster="fixture", date="1700000000",
                             subject=f'"{path.name}" yEnc (1/{count})')
        ET.SubElement(ET.SubElement(item, "groups"), "group").text = "alt.test"
        segments = ET.SubElement(item, "segments")
        for index in range(count):
            number = index + 1
            start = PIECE * index
            part = data[start:start+PIECE]
            key = f"{path.name}-{number}@local.invalid"
            encoded, crc = sabctools.yenc_encode(part)
            # Omit whole articles. PAR2 can rebuild one 4-block gap but
            # cannot rebuild five gaps from the 12 supplied parity blocks.
            missing = path.name == filename and 2 <= number <= 1 + gaps
            if not missing:
                header = (f"=ybegin part={number} total={count} line=128 size={len(data)} name={path.name}\r\n"
                          f"=ypart begin={start+1} end={start+len(part)}\r\n")
                footer = f"=yend size={len(part)} part={number} pcrc32={crc:08x}"
                if number == count:
                    footer += f" crc32={zlib.crc32(data):08x}"
                body = header.encode() + encoded + b"\r\n" + footer.encode() + b"\r\n.\r\n"
            ARTICLES[key] = (name, None if missing else body)
            ET.SubElement(segments, "segment", bytes=str(len(part)), number=str(number)).text = key
    ET.ElementTree(tree).write(ROOT / (name + ".nzb"), encoding="UTF-8", xml_declaration=True)


class News(socketserver.StreamRequestHandler):
    def handle(self):
        self.connection.settimeout(60)

        def say(line):
            self.wfile.write(line.encode() + b"\r\n")

        say("200 Local test feed")
        while request := self.rfile.readline(512):
            fields = request.decode("ascii").strip().split()
            if not fields:
                return
            cmd = fields[0].upper()
            if cmd == "QUIT":
                say("205 Done")
                return
            if cmd == "MODE":
                say("200 Ready")
            elif cmd == "GROUP":
                say("211 200 1 200 alt.test")
            elif cmd == "CAPABILITIES":
                say("101 Supported\r\nVERSION 2\r\nREADER\r\n.")
            elif cmd in ("BODY", "ARTICLE", "STAT"):
                key = fields[-1].strip("<>")
                if key not in ARTICLES:
                    say("430 No article")
                    continue
                name, data = ARTICLES[key]
                deadline = time.monotonic() + 40
                while not (ROOT / (name + ".go")).exists():
                    if time.monotonic() > deadline:
                        return
                    time.sleep(.025)
                time.sleep(.43 if SUSTAINED else .085)
                if data is None:
                    (ROOT / (name + ".missing")).touch()
                    say("430 Missing test article")
                elif cmd == "STAT":
                    say(f"223 1 <{key}>")
                else:
                    if cmd == "ARTICLE":
                        say(f"220 1 <{key}>\r\nMessage-ID: <{key}>\r\n")
                    else:
                        say(f"222 1 <{key}>")
                    self.wfile.write(data)
                    (ROOT / (name + ".sent")).touch()
            else:
                say("500 Unsupported")


if __name__ == "__main__":
    if os.environ.get("DISKBEACON_ISOLATED") != "yes" or os.listdir("/sys/class/net") != ["lo"]:
        raise SystemExit("Use the isolated transfer lab")
    ROOT.mkdir(mode=0o700)
    if SUSTAINED:
        make_torrent("sustained.bin", 512)
        make_news("longrun", archive=True, gaps=1)
    else:
        make_torrent("alone.bin", 24)
        make_torrent("paired.bin", 96)
        make_news("plain")
        make_news("repair", archive=True, gaps=1)
        make_news("paronly", gaps=1)
        make_news("clean", archive=True)
        make_news("together", archive=True, gaps=1)
        make_news("beyond", archive=True, gaps=5)
    with socketserver.ThreadingTCPServer(("127.0.0.1", 9393), Peer) as peers, \
            socketserver.ThreadingTCPServer(("127.0.0.1", 9494), News) as news:
        threading.Thread(target=peers.serve_forever, daemon=True).start()
        (ROOT / "ready").touch()
        news.serve_forever()


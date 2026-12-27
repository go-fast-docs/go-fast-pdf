# Copyright 2025-2026 Andrew O'Shei
# SPDX-License-Identifier: Apache-2.0

"""Makes the test data of package jpx: one picture, coded by OpenJPEG
(opj_compress, and Pillow, which has it inside) and by JasPer in the ways
that they offer.

    python3 gen.py   (needs Pillow, opj_compress, opj_decompress, jasper)

image.ppm is the picture in colour, image.pgm in gray and image16.pgm in
gray of 16 bits. The files NAME.jp2 and NAME.j2k without loss are to give
one of them; NAME.ppm is what OpenJPEG decodes NAME.jp2 to, for those
with loss.

The files in ref are made by TestReferences (ref_test.go), not here.
"""
import math, os, subprocess, tempfile
from PIL import Image, ImageDraw

W, H = 45, 37
img = Image.new("RGB", (W, H), (250, 248, 240))
for x in range(W):
    for y in range(18, H):
        img.putpixel((x, y), (int(127 + 120 * math.sin(x / 5)), y * 6, int(127 + 120 * math.cos(x * y / 60))))
d = ImageDraw.Draw(img)
d.text((2, 1), "Jpx 2000", fill=(10, 20, 120))
d.ellipse((24, 14, 42, 32), outline=(200, 0, 0), width=2)
gray = img.convert("L")
img.save("image.ppm")
gray.save("image.pgm")
deep = Image.new("I;16", (W, H))
for y in range(H):
    for x in range(W):
        deep.putpixel((x, y), gray.getpixel((x, y)) * 257 ^ (x * y & 255))
with open("image16.pgm", "wb") as f:
    f.write(b"P5\n%d %d\n65535\n" % (W, H))
    for y in range(H):
        for x in range(W):
            f.write(deep.getpixel((x, y)).to_bytes(2, "big"))

alpha = Image.linear_gradient("L").resize((W, H))
alpha.save("alpha.pgm")
rgba = img.copy()
rgba.putalpha(alpha)

img.save("colour.jp2", irreversible=False)
img.save("colour-loss.jp2", irreversible=True, quality_mode="rates", quality_layers=[20, 8, 3])
deep.save("gray16.jp2", irreversible=False)
rgba.save("opacity.jp2", irreversible=False)


def opj(name, src, *args):
    subprocess.run(["opj_compress", "-i", src, "-o", name, *args], check=True, stdout=subprocess.DEVNULL)


for order in ("LRCP", "RLCP", "RPCL", "PCRL", "CPRL"):
    opj(order.lower() + ".j2k", "image.ppm", "-p", order, "-n", "4", "-r", "12,4,1", "-c", "[32,32],[16,16],[16,16]",
        "-b", "8,8", "-t", "31,29", "-d", "5,3", "-T", "2,1", "-SOP", "-EPH")
opj("styles.j2k", "image.pgm", "-M", "63", "-r", "6,1", "-b", "16,16")
opj("deep-loss.j2k", "image16.pgm", "-I", "-n", "3", "-t", "31,29")
opj("bypass.j2k", "image16.pgm", "-M", "1", "-b", "32,32")
opj("changes.j2k", "image.ppm", "-n", "4", "-POC", "T1=0,0,1,2,3,CPRL/T1=2,0,1,4,3,RLCP")
opj("region.j2k", "image.pgm", "-ROI", "c=0,U=9")
subprocess.run(["jasper", "-f", "image.ppm", "-F", "jasper.jp2", "-T", "jp2", "-O", "mode=int", "-O", "tilewidth=20",
                "-O", "tileheight=20", "-O", "segsym", "-O", "vcausal", "-O", "ilyrrates=0.1,0.3"], check=True)

with tempfile.TemporaryDirectory() as tmp:
    out = os.path.join(tmp, "out.ppm")
    subprocess.run(["opj_decompress", "-i", "colour-loss.jp2", "-o", out], check=True, stdout=subprocess.DEVNULL)
    Image.open(out).save("colour-loss.ppm")

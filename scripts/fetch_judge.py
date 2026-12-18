"""Build-only fetch of digest-pinned FLAN-T5 and SNLI validation examples."""
from hashlib import sha256
import io
import json
from pathlib import Path
import time
import urllib.request

import pyarrow.parquet as pq

ROOT = Path("/judge")
ROOT.mkdir()
MODEL = "Xenova/flan-t5-base/resolve/c6a1b98a4a35e1063d88edaceef4dc52cf3b2784/"
SNLI = "datasets/stanfordnlp/snli/resolve/cdb5c3d5eed6ead6e5a341c8e56e669bb666725b/"


def fetch(path, digest):
    for attempt in range(3):
        try:
            with urllib.request.urlopen("https://huggingface.co/" + path, timeout=120) as r:
                data = r.read()
            break
        except OSError:
            if attempt == 2:
                raise
            time.sleep(3)
    if sha256(data).hexdigest() != digest:
        raise ValueError("Judge asset checksum mismatch")
    return data


for name, digest in {
    "tokenizer.json": "d7af4599a1914d04aaf44839418757f40ccca4c78033edeba369484978378335",
    "onnx/encoder_model_quantized.onnx": "ea3f6bf594f5e4133311a59d54d3471ae2440bbe613bca398248c2bd32a5b6ec",
    "onnx/decoder_model_quantized.onnx": "da32795e448c704c40a9bfd52eb0aefb3cd976555d0747ed0227c6653bad0410",
}.items():
    (ROOT / Path(name).name).write_bytes(fetch(MODEL + name, digest))

data = fetch(SNLI + "plain_text/validation-00000-of-00001.parquet",
             "00f5ed8deaed007fef3022f0215b287efbab815b1bb31ac3f3ff4f4129d41ffe")
rows = pq.read_table(io.BytesIO(data)).to_pylist()
# SNLI (Bowman et al., 2015, CC BY-SA 4.0). First distinct premises per label.
seen = set()
sample = []
for label, count in [(0, 20), (1, 10), (2, 10)]:
    for row in rows:
        if row["label"] == label and row["premise"] not in seen:
            seen.add(row["premise"])
            sample.append([row["premise"], row["hypothesis"], label == 0])
            count -= 1
            if not count:
                break
if len(sample) != 40:
    raise ValueError("Invalid calibration sample")
(ROOT / "calibration.json").write_text(json.dumps(sample))

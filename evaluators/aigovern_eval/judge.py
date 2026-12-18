"""Pinned, CPU-only binary entailment judge. No tools or outbound inference."""
from functools import lru_cache
from hashlib import sha256
from importlib.metadata import version
import json
from pathlib import Path

MODEL = "Xenova/flan-t5-base@c6a1b98a4a35e1063d88edaceef4dc52cf3b2784"
PROMPT = "Premise: {context}\nHypothesis: {claim}\nCan we conclude the hypothesis from the premise? Answer yes or no."
FLOOR = 0.75


class Judge:
    def __init__(self, root=Path("/judge")):
        import onnxruntime as ort
        from tokenizers import Tokenizer

        self.tokenizer = Tokenizer.from_file(str(root / "tokenizer.json"))
        self.tokenizer.no_truncation()
        options = ort.SessionOptions()
        options.intra_op_num_threads = 2
        options.inter_op_num_threads = 1
        self.encoder, self.decoder = [
            ort.InferenceSession(str(root / f"{part}_model_quantized.onnx"), options,
                                 providers=["CPUExecutionProvider"])
            for part in ("encoder", "decoder")]
        labels = [self.tokenizer.encode(word, add_special_tokens=False).ids
                  for word in ("yes", "no")]
        if any(len(ids) != 1 for ids in labels):
            raise RuntimeError("Unexpected judge vocabulary")
        self.yes, self.no = [ids[0] for ids in labels]
        self.calibration = (root / "calibration.json").read_bytes()

    @lru_cache(maxsize=2048)
    def supports(self, context: str, claim: str) -> bool:
        import numpy as np

        if not context.strip() or not claim.strip() or len(claim) > 4096:
            return False
        prompt = PROMPT.format(context=context, claim=claim)
        tokens = self.tokenizer.encode(prompt).ids
        if len(tokens) > 512:
            return False
        ids = np.array([tokens], dtype=np.int64)
        mask = np.ones_like(ids)
        hidden, = self.encoder.run(None, {"input_ids": ids, "attention_mask": mask})
        logits = self.decoder.run(["logits"], {
            "input_ids": np.zeros((1, 1), dtype=np.int64),
            "encoder_attention_mask": mask, "encoder_hidden_states": hidden,
        })[0][0, 0]
        if not np.isfinite(logits).all():
            raise RuntimeError("Invalid judge output")
        return bool(logits[self.yes] > logits[self.no])

    def calibrate(self):
        data = json.loads(self.calibration)
        if len(data) != 40:
            raise ValueError("Missing calibration examples")
        correct = sum(self.supports(p, h) == label for p, h, label in data)
        return dict(model=MODEL, prompt_sha256=sha256(PROMPT.encode()).hexdigest(),
                    calibration_sha256=sha256(self.calibration).hexdigest(),
                    calibration_correct=correct, calibration_total=len(data),
                    runtime=version("onnxruntime"), tokenizer=version("tokenizers"))

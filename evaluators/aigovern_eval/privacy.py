"""Offline structured PII detection. No network, model download or raw-value logging."""
from functools import lru_cache

from presidio_analyzer import Pattern, PatternRecognizer
from presidio_analyzer.predefined_recognizers import (
    CreditCardRecognizer, IbanRecognizer, PhoneRecognizer, UsSsnRecognizer,
)


def scanner():
    # EmailRecognizer's suffix validator can fetch remote lists. Match locally,
    # including synthetic .invalid addresses used by privacy regression tests.
    recognizers = (
        PatternRecognizer(supported_entity="EMAIL_ADDRESS", patterns=[
            Pattern("email", r"[\w.+-]+@[\w-]+(?:\.[\w-]+)+", 0.9)]),
        UsSsnRecognizer(), CreditCardRecognizer(), IbanRecognizer(), PhoneRecognizer(),
    )

    @lru_cache(maxsize=1024)
    def contains_pii(text: str) -> bool:
        return any(rec.analyze(text=text, entities=rec.supported_entities)
                   for rec in recognizers)

    return contains_pii

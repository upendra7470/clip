"""Offline image recognition and scan layout reconstruction."""

from dataclasses import dataclass
from statistics import median
from threading import local

from PIL import Image, ImageOps

MAX_PIXELS = 25_000_000
MAX_EDGE = 2400
_engines = local()


@dataclass(frozen=True)
class Word:
    text: str
    box: tuple[float, float, float, float]
    confidence: float


def check_image(image):
    if max(image.size) > 20_000 or image.width * image.height > MAX_PIXELS:
        raise ValueError("image exceeds Clip Python's dimension or 25-megapixel limit")


def _engine():
    if not hasattr(_engines, "ocr"):
        import onnxruntime
        from rapidocr_onnxruntime import RapidOCR

        onnxruntime.disable_telemetry_events()

        _engines.ocr = RapidOCR(intra_op_num_threads=1, inter_op_num_threads=1)
    return _engines.ocr


def positioned(image):
    check_image(image)
    size = image.size
    preview = image.convert("RGB")
    preview.thumbnail((MAX_EDGE, MAX_EDGE))
    try:
        engine = _engine()
    except ModuleNotFoundError as error:
        if error.name not in {"onnxruntime", "rapidocr_onnxruntime"}:
            raise
        from .tesseract import words

        return words(image, "eng")
    import numpy as np

    array = np.asarray(preview)[:, :, ::-1].copy()
    result, _ = engine(array)
    words = []
    for vertices, text, confidence in result or ():
        if not text.strip():
            continue
        xs, ys = zip(*vertices)
        box = (
            min(xs) * size[0] / preview.width,
            min(ys) * size[1] / preview.height,
            max(xs) * size[0] / preview.width,
            max(ys) * size[1] / preview.height,
        )
        words.append(Word(text.strip(), box, float(confidence)))
    return words


def render(words, layout="auto"):
    rows = []
    for word in sorted(
        words, key=lambda item: (item.box[1] + item.box[3], item.box[0])
    ):
        center = (word.box[1] + word.box[3]) / 2
        height = max(1, word.box[3] - word.box[1])
        if rows and abs(center - rows[-1][0]) <= height * 0.45:
            rows[-1][1].append(word)
        else:
            rows.append((center, [word]))
    if not words:
        return ""
    char_width = max(
        1, median((word.box[2] - word.box[0]) / len(word.text) for word in words)
    )
    origin = min(word.box[0] for word in words)
    lines = []
    for _, row in rows:
        line = ""
        end = origin
        for word in sorted(row, key=lambda item: item.box[0]):
            gap = round((word.box[0] - end) / char_width)
            if layout == "exact":
                separator = " " * min(160, max(1 if line else 0, gap))
            elif layout == "auto" and line and gap >= 4:
                separator = "\t"
            else:
                separator = " " if line else ""
            line += separator + word.text
            end = word.box[2]
        lines.append(line)
    return "\n".join(lines)


def select_candidate(candidates):
    """Prefer confident OCR retries without losing most baseline content.

    Coverage is measured in recognized non-whitespace characters, not document
    accuracy. The baseline can be empty when the source is rotated or faint.
    """
    baseline = candidates[0]
    baseline_size = sum(len(word.text) for word in baseline)

    def size(words):
        return sum(len(word.text) for word in words)

    def score(words):
        return sum(len(word.text) * word.confidence**2 for word in words)

    eligible = [words for words in candidates if size(words) * 2 >= baseline_size]
    return max(eligible, key=score)


def recognize(image, *, layout="auto", enhance=False, language="auto"):
    from .tesseract import LANGUAGES, words

    image = ImageOps.exif_transpose(image)
    check_image(image)
    if language in LANGUAGES:
        return render(words(image, LANGUAGES[language]), layout)
    if language not in {"auto", "en", "eng"}:
        raise ValueError("Unsupported OCR language. Use en, te, eng+tel, hi, ta or kn.")
    baseline = positioned(image)
    if (
        not enhance
        and baseline
        and median(word.confidence for word in baseline) >= 0.75
    ):
        return render(baseline, layout)
    # Keep input orientation for the fast path. Compare retry confidence and coverage.
    grayscale = ImageOps.autocontrast(image.convert("L"))
    candidates = [baseline, positioned(grayscale)]
    for angle in (90, 180, 270):
        candidates.append(positioned(grayscale.rotate(angle, expand=True)))
    return render(select_candidate(candidates), layout)

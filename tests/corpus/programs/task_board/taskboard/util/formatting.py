"""String helpers for slugs and short report fields."""


def slugify(text):
    cleaned = text.lower().replace("!", "").replace(".", "").replace(",", "")
    return "-".join(cleaned.split())


def truncate(text, limit):
    if len(text) <= limit:
        return text
    return text[: limit - 3] + "..."

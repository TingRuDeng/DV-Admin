"""员工姓名拼音派生：全拼与首字母的多音变体。

仅对姓名首字（复姓为首两字）应用姓氏读音优先表，不修改 ``pypinyin`` 的全局
词典，避免同一读音规则污染姓名其他位置。变体按字符读音数、总变体数和列长度
三层上限收敛，保证任何姓名都能稳定写入定长字段。
"""
from __future__ import annotations

import re
import unicodedata

from pypinyin import Style
from pypinyin import pinyin as pypinyin_pinyin

# 每个字符最多保留的读音数，以及全拼/首字母的最多变体数。
MAX_READINGS_PER_CHAR = 3
MAX_VARIANTS = 8

# 常见多音姓氏读音；pypinyin 的其余读音继续作为候选保留。
SURNAME_READINGS = {
    "单": "shan",
    "解": "xie",
    "曾": "zeng",
    "仇": "qiu",
    "查": "zha",
    "区": "ou",
    "朴": "piao",
    "乐": "yue",
    "任": "ren",
    "沈": "shen",
    "纪": "ji",
    "重": "chong",
    "秘": "bi",
    "盖": "ge",
    "折": "she",
    "贾": "jia",
    "缪": "miao",
    "柏": "bai",
    "宁": "ning",
    "冼": "xian",
    "覃": "qin",
    "繁": "po",
    "种": "chong",
}

# 复姓前两字的读音优先表；未列出的复姓按姓氏表与 pypinyin 读音回退。
COMPOUND_SURNAME_READINGS = {
    "单于": ("chan", "yu"),
    "尉迟": ("yu", "chi"),
    "长孙": ("zhang", "sun"),
    "万俟": ("mo", "qi"),
    "澹台": ("tan", "tai"),
}

_HAN_CHARACTER = re.compile(r"^[\u3400-\u4dbf\u4e00-\u9fff\uf900-\ufaff]$")

NAME_PINYIN_MAX_LENGTH = 255
NAME_PINYIN_INITIALS_MAX_LENGTH = 128


def _is_han(character: str) -> bool:
    return bool(_HAN_CHARACTER.match(character))


def _han_readings(character: str) -> list[str]:
    """返回汉字去声调的小写读音，保持 pypinyin 的原始顺序。"""
    readings: list[str] = []
    for group in pypinyin_pinyin(character, style=Style.NORMAL, heteronym=True):
        for reading in group:
            value = str(reading).strip().lower()
            if value and value not in readings:
                readings.append(value)
    return readings or [character.lower()]


def _prioritise(readings: list[str], preferred: str) -> list[str]:
    """把姓氏读音排到第一位，并保留其余读音至多 ``MAX_READINGS_PER_CHAR`` 个。"""
    ordered = [preferred, *(reading for reading in readings if reading != preferred)]
    return ordered[:MAX_READINGS_PER_CHAR]


def _tokens(name: str) -> list[dict]:
    """按汉字逐字、非汉字连续字符成组切分，空白只作分隔。"""
    tokens: list[dict] = []
    buffer: list[str] = []

    def flush_buffer() -> None:
        if not buffer:
            return
        value = "".join(buffer).lower()
        tokens.append(
            {"readings": [value], "initials": [value[0]], "is_han": False}
        )
        buffer.clear()

    for character in name:
        if character.isspace():
            flush_buffer()
        elif _is_han(character):
            flush_buffer()
            tokens.append(
                {
                    "character": character,
                    "readings": _han_readings(character),
                    "initials": [],
                    "is_han": True,
                }
            )
        else:
            buffer.append(character)
    flush_buffer()

    for token in tokens:
        if not token["is_han"]:
            continue
        token["initials"] = [reading[0] for reading in token["readings"]]

    _apply_surname_readings(tokens)
    return tokens


def _apply_surname_readings(tokens: list[dict]) -> None:
    """只调整姓名开头的汉字读音，复姓优先于单字姓氏表。"""
    if not tokens or not tokens[0]["is_han"]:
        return
    compound = (
        tokens[0]["character"] + tokens[1]["character"]
        if len(tokens) > 1 and tokens[1]["is_han"]
        else ""
    )
    if compound in COMPOUND_SURNAME_READINGS:
        first, second = COMPOUND_SURNAME_READINGS[compound]
        tokens[0]["readings"] = _prioritise(tokens[0]["readings"], first)
        tokens[1]["readings"] = _prioritise(tokens[1]["readings"], second)
    else:
        preferred = SURNAME_READINGS.get(tokens[0]["character"])
        if preferred:
            tokens[0]["readings"] = _prioritise(tokens[0]["readings"], preferred)
    for token in tokens[:2]:
        if token["is_han"]:
            token["initials"] = [reading[0] for reading in token["readings"]]


def _variants(tokens: list[dict], field: str) -> list[str]:
    variants = [""]
    for token in tokens:
        expanded: list[str] = []
        for prefix in variants:
            for option in token[field]:
                candidate = f"{prefix}{option}"
                if candidate not in expanded:
                    expanded.append(candidate)
        variants = expanded[:MAX_VARIANTS]
    return variants


def _join_with_limit(variants: list[str], limit: int) -> str:
    text = ""
    for variant in variants:
        candidate = variant if not text else f"{text} {variant}"
        if len(candidate) > limit:
            break
        text = candidate
    return text


def build_user_pinyin(name: str | None) -> tuple[str, str]:
    """返回 ``(name_pinyin, name_pinyin_initials)``；空姓名返回两个空串。"""
    if not isinstance(name, str):
        return "", ""
    normalized = unicodedata.normalize("NFKC", name).strip()
    if not normalized:
        return "", ""
    tokens = _tokens(normalized)
    if not tokens:
        return "", ""
    return (
        _join_with_limit(_variants(tokens, "readings"), NAME_PINYIN_MAX_LENGTH),
        _join_with_limit(_variants(tokens, "initials"), NAME_PINYIN_INITIALS_MAX_LENGTH),
    )

"""Decision logic of the text check: no models in here, so it is unit-testable.

A poster is judged from the text boxes found on it (as a percentage of the
poster's area) and from how well the title was read:

  text      a box covers >= TEXT_BOX_PCT, or a title variant (or a part of one)
            was read with a match >= TITLE_MATCH
  clean     nothing above CLEAN_BOX_PCT (in the 1280 px pass and the 640 px one)
            and no partial title match >= PARTIAL_MATCH; only these posters may
            get the title logo
  textless  neither: counts as textless, but gets no title logo

Titles are matched against each read text (one box) on its own; short Latin
titles only as whole words, generic parts ("Season 2", "The Movie") not at all.

Two profiles. "anime" (the default, Kitsu/MAL posters) is the rule above.
"general" (other posters, e.g. TheTVDB's) detects at 1280, 640, and 320 px (large
stylised titles only show up as text at the small sizes) and lets a big box
count only when letters were read in it (decide_general): on live-action
posters the detector also boxes faces, smoke, and rings. Trial (TVDB, 222
posters): titles judged text 158 -> 160 of 167, no-text posters judged text
7 -> 0 of 41.
"""
import re
import unicodedata

# Bump when thresholds, matching rules, or models change: the app checks older results again.
# "3": opencv-python 4.11 replaced opencv-python-headless 4.10; resizing can move box
# sizes near the thresholds, so the anime verdicts of "2" are checked again once.
CHECK_VERSION = "3"
# The same for the "general" profile; its own value, so a change to one profile
# doesn't make the app check the other profile's posters again.
GENERAL_VERSION = "g1"
PROFILES = ("anime", "general")

TEXT_BOX_PCT = 2.0
CLEAN_BOX_PCT = 0.2
TITLE_MATCH = 90.0
PARTIAL_MATCH = 60.0
MIN_READ_SCORE = 0.3
# "general": a big box needs a read text of >= CONFIRM_LETTERS letters at >= CONFIRM_SCORE.
CONFIRM_LETTERS = 3
CONFIRM_SCORE = 0.5

# Reading models (PP-OCRv5 mobile) and the languages each covers. "ch" reads
# Chinese, Japanese, and English; "latin" 30+ Latin-script languages.
MODEL_LANGS = {
    "ch": {"zh", "ja", "en"},
    "latin": {"en", "de", "fr", "es", "it", "pt", "nl", "pl", "tr", "sv", "da", "no", "nb", "fi", "cs", "sk",
             "ro", "hu", "hr", "sl", "sq", "id", "ms", "vi", "ca", "et", "lt", "lv", "is", "af", "sw", "la"},
    "eslav": {"ru", "uk", "be"},
    "korean": {"ko"},
    "th": {"th"},
    "el": {"el"},
}


def models_for(langs):
    """The reading models for the request's languages. "ch" is always in (it
    reads Japanese, the usual original language of anime posters); a language
    no model covers falls back to "latin"."""
    wanted = {"ch"}
    for raw in langs or []:
        code = (raw or "").lower().split("-")[0].split("_")[0]
        if not code:
            continue
        hit = [m for m, covered in MODEL_LANGS.items() if code in covered]
        wanted.update(hit if hit else ["latin"])
    if len(wanted) == 1 and not langs:
        wanted.add("latin")
    return sorted(wanted)


def norm(s):
    s = unicodedata.normalize("NFKC", s).casefold()
    return "".join(c for c in s if c.isalnum())


def _words(s):
    """Lower-cased alphanumeric words of s ("K-On!" -> ["k", "on"])."""
    return re.findall(r"[^\W_]+", unicodedata.normalize("NFKC", s).casefold())


def _cjk(n):
    return any(ord(c) > 0x2E80 for c in n)


_SPLIT = re.compile(r"\s*(?::|–|—|~|\s-\s|\bthe movie\b)\s*", re.IGNORECASE)

# Words a split part may consist of and still say nothing about the title:
# "Season 2", "2nd Season", "Final Season Part 2", "The Movie", "OVA", "II", ...
_GENERIC_WORDS = {
    "the", "season", "final", "part", "movie", "film", "ova", "ona", "oav", "special", "specials",
    "animation", "first", "second", "third", "fourth", "fifth", "sixth", "seventh", "eighth", "ninth", "tenth",
}
_GENERIC_WORD = re.compile(r"\d+|\d+(?:st|nd|rd|th)|x{0,2}(?:ix|iv|v?i{0,3})")

# Below this length (Latin script) a title only counts as a whole word or line.
SHORT_TITLE = 5
# Shortest part (Latin script, single word) that counts on its own.
MIN_PART = 6
# Shortest title or part that is matched fuzzily.
MIN_FUZZY = 6


def _generic(part):
    words = _words(part)
    return bool(words) and all(w in _GENERIC_WORDS or _GENERIC_WORD.fullmatch(w) for w in words)


def _usable(n):
    # 2-character titles only in CJK (too many accidental hits otherwise)
    return len(n) >= 3 or (len(n) == 2 and _cjk(n))


def _part_usable(part):
    """A split part counts on its own only if it says something about the
    title: not generic, and >= 2 words or >= MIN_PART letters (CJK: 2)."""
    n = norm(part)
    if _generic(part) or not _usable(n):
        return False
    return _cjk(n) or len(_words(part)) >= 2 or len(n) >= MIN_PART


def title_parts(titles):
    """Every title variant plus its usable parts split at ':', dashes, '~', and
    "The Movie" ("Fairy Tail: Dragon Cry" -> "Fairy Tail", "Dragon Cry").
    Generic or very short parts ("Season 2", "The Final Season", "Air") are
    left out; full variants are always kept."""
    out, seen = [], set()
    cands = [t for t in titles or []]
    cands += [p for t in titles or [] for p in _SPLIT.split(t) if p and _part_usable(p)]
    for cand in cands:
        n = norm(cand)
        if n and n not in seen:
            seen.add(n)
            out.append(cand)
    return out


def _whole(title, line):
    """title appears in line as whole words (or is the whole line)."""
    n, lw = norm(title), _words(line)
    for i in range(len(lw)):
        run = ""
        for w in lw[i:]:
            run += w
            if run == n:
                return True
            if len(run) >= len(n):
                break
    return False


def title_match(titles, texts):
    """Best match (0-100) of any title variant or part in a single read text
    (one box): texts of different boxes are never joined."""
    from rapidfuzz import fuzz

    lines = [(t, norm(t)) for t in texts or []]
    lines = [(t, n) for t, n in lines if n]
    best = 0.0
    for t in title_parts(titles):
        n = norm(t)
        if not _usable(n):
            continue
        short = len(n) < SHORT_TITLE and not _cjk(n)
        for raw, line in lines:
            if (_whole(t, raw) if short else n in line):
                return 100.0
            if len(n) >= MIN_FUZZY and len(line) >= 0.6 * len(n):
                best = max(best, float(fuzz.partial_ratio(n, line)))
    return best


def decide(max_box_pct, match, small_box_pct=0.0):
    """small_box_pct is the largest box of a second detection pass on a 640 px
    copy. It only guards "clean" (the title logo): the coarser pass finds
    stylised titles the 1280 px pass splits into tiny boxes (trial: titled
    posters judged clean 5/138 -> 1/138)."""
    if max_box_pct >= TEXT_BOX_PCT or match >= TITLE_MATCH:
        return "text"
    if max_box_pct <= CLEAN_BOX_PCT and small_box_pct <= CLEAN_BOX_PCT and match < PARTIAL_MATCH:
        return "clean"
    return "textless"


def decide_general(max_box_pct, match, confirmed):
    """The "general" profile. confirmed: a box >= TEXT_BOX_PCT had readable
    letters in it (readable). max_box_pct is the largest box of every pass."""
    if match >= TITLE_MATCH or confirmed:
        return "text"
    if max_box_pct <= CLEAN_BOX_PCT and match < PARTIAL_MATCH:
        return "clean"
    return "textless"


def readable(text, score):
    """A read text that proves a box holds lettering: >= CONFIRM_LETTERS letters
    (any script; digits don't count) read with >= CONFIRM_SCORE."""
    return score >= CONFIRM_SCORE and sum(c.isalpha() for c in text) >= CONFIRM_LETTERS


def profile_of(raw):
    """The request's profile: missing or empty is "anime"; None for an unknown one."""
    if not raw:
        return "anime"
    return raw if raw in PROFILES else None


def version_for(profile):
    return GENERAL_VERSION if profile == "general" else CHECK_VERSION

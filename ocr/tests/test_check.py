import os
import sys

sys.path.insert(0, os.path.join(os.path.dirname(__file__), ".."))

import check  # noqa: E402


def test_decide():
    assert check.decide(0.0, 0) == "clean"
    assert check.decide(0.2, 59) == "clean"
    assert check.decide(0.5, 0) == "textless"      # small box: textless, but no title logo
    assert check.decide(0.0, 75) == "textless"     # partial title match: no title logo
    assert check.decide(2.0, 0) == "text"          # a big box
    assert check.decide(0.0, 90) == "text"         # the title was read
    assert check.decide(1.9, 89) == "textless"


def test_decide_640_pass_guards_only_clean():
    # A box only the coarse 640 px pass found: no title logo, but still textless.
    assert check.decide(0.1, 0, 0.5) == "textless"
    assert check.decide(0.1, 0, 0.2) == "clean"
    # It never makes a poster "text" on its own.
    assert check.decide(0.1, 0, 5.0) == "textless"
    assert check.decide(2.0, 0, 0.0) == "text"


def test_models_for():
    assert check.models_for(["en"]) == ["ch", "latin"]
    assert check.models_for(["de", "en", "ja"]) == ["ch", "latin"]
    assert check.models_for(["ru"]) == ["ch", "eslav"]
    assert check.models_for(["ko-KR"]) == ["ch", "korean"]
    assert check.models_for(["xx"]) == ["ch", "latin"]      # unknown language: latin
    assert check.models_for([]) == ["ch", "latin"]


def test_title_parts():
    parts = check.title_parts(["Fairy Tail: Dragon Cry", "Gintama: The Movie"])
    assert "Fairy Tail" in parts and "Dragon Cry" in parts and "Gintama" in parts
    assert "Fairy Tail: Dragon Cry" in parts


def test_title_match():
    assert check.title_match(["Akira"], ["AKIRA"]) == 100.0
    assert check.title_match(["Fairy Tail: Dragon Cry"], ["FAIRY TAIL"]) == 100.0      # a part of the title
    assert check.title_match(["Fairy Tail"], ["Fairy Tall"]) >= 85                     # a small misread
    assert check.title_match(["Fairy Tail"], ["something else entirely"]) < 60
    assert check.title_match(["Ab"], ["ab"]) == 0.0                                    # 2 Latin chars: too short
    assert check.title_match(["進撃"], ["進撃の巨人"]) == 100.0   # 2 CJK chars are fine
    assert check.title_match([], ["anything"]) == 0.0


def test_title_match_per_line():
    # texts of different boxes are never glued together
    assert check.title_match(["Fairy Tail"], ["FAIRY", "TAIL"]) < 60
    assert check.title_match(["Monster"], ["MON", "STER"]) < 60
    assert check.title_match(["Monster"], ["directed by", "MONSTER"]) == 100.0
    # fuzzy matching only within one line
    assert check.title_match(["Fairy Tail"], ["music by Fairy", "Tall Studio"]) < 90


def test_title_match_short_titles():
    # short Latin titles only as a whole word or a whole line
    assert check.title_match(["Air"], ["AIR"]) == 100.0
    assert check.title_match(["Air"], ["Air Force"]) == 100.0
    assert check.title_match(["Air"], ["HAIR SALON"]) == 0.0
    assert check.title_match(["Air"], ["chair"]) == 0.0
    assert check.title_match(["K-On!"], ["K-ON!"]) == 100.0
    assert check.title_match(["K-On!"], ["KON"]) == 100.0
    assert check.title_match(["K-On!"], ["k on"]) == 100.0
    assert check.title_match(["K-On!"], ["Ikkonzome"]) == 0.0
    assert check.title_match(["Kanon"], ["KANON 2006"]) == 100.0       # 5 characters: substring again
    # CJK keeps the 2-character minimum and substring matching
    assert check.title_match(["銀魂"], ["銀魂完結篇"]) == 100.0


def test_title_match_no_fuzzy_for_short_titles():
    assert check.title_match(["Akira"], ["AKIRO"]) < 60            # 5 characters: exact only
    assert check.title_match(["Spriggan"], ["SPRIGGAM"]) >= 85      # 8 characters: fuzzy


def test_generic_parts():
    for part in ["Season 2", "2nd Season", "Final Season", "The Final Season", "Final Season Part 2",
                 "Part II", "The Movie", "Movie", "Film", "OVA", "ONA", "Specials", "The Animation",
                 "2", "IV", "Second Season", "season 3 part 1"]:
        assert check._generic(part), part
    for part in ["Dragon Cry", "Brotherhood", "Final Fantasy", "Mix", "Season of Love"]:
        assert not check._generic(part), part


def test_title_parts_rules():
    parts = check.title_parts(["Attack on Titan: The Final Season Part 2", "Gintama: Yorinuki",
                               "Lupin III: Dead", "Fairy Tail: Dragon Cry", "Season 2", "進撃の巨人: 完結編"])
    assert "Attack on Titan: The Final Season Part 2" in parts    # full variants always stay
    assert "Attack on Titan" in parts
    assert "The Final Season Part 2" not in parts                # generic part
    assert "Yorinuki" in parts                                   # one word, >= 6 letters
    assert "Dead" not in parts                                   # one word, < 6 letters
    assert "Lupin III" in parts and "Dragon Cry" in parts        # two words
    assert "Season 2" in parts                                   # a full variant, even if generic
    assert "完結編" in parts                                       # CJK part, >= 2 characters
    assert check.title_match(["Attack on Titan: The Final Season"], ["THE FINAL SEASON"]) < 90
    assert check.title_match(["Lupin III: Dead"], ["DEAD"]) == 0.0


def test_animetext_switch():
    import server
    assert server.animetext_enabled({"OCR_ANIMETEXT_ENABLED": "true"})
    assert server.animetext_enabled({"OCR_ANIMETEXT_ENABLED": " TRUE "})
    assert server.animetext_enabled({"OCR_ANIMETEXT_ENABLED": "1"})
    assert not server.animetext_enabled({"OCR_ANIMETEXT_ENABLED": "false"})
    assert not server.animetext_enabled({"OCR_ANIMETEXT_ENABLED": ""})
    assert not server.animetext_enabled({"OCR_ANIMETEXT": "1"})  # the old name is gone
    assert not server.animetext_enabled({})


def test_decide_general_reads_before_trusting_a_big_box():
    # A big box counts only when letters were read in it (faces, smoke, rings: no letters).
    assert check.decide_general(8.0, 0, confirmed=False) == "textless"
    assert check.decide_general(8.0, 0, confirmed=True) == "text"
    assert check.decide_general(0.5, 95, confirmed=False) == "text"     # the title was read
    assert check.decide_general(0.1, 0, confirmed=False) == "clean"
    assert check.decide_general(0.1, 70, confirmed=False) == "textless"  # partial title: no logo
    assert check.decide_general(0.3, 0, confirmed=False) == "textless"


def test_readable_needs_three_letters_at_half_confidence():
    assert check.readable("ROME", 0.9)
    assert check.readable("Furge", 0.6)           # a misread script logo still counts
    assert not check.readable("ROME", 0.4)        # too unsure
    assert not check.readable("1634", 0.9)        # digits only
    assert not check.readable("ne", 0.9)          # two letters
    assert check.readable("将軍の", 0.8)            # CJK letters count


def test_profiles_have_their_own_version():
    assert check.version_for("anime") == check.CHECK_VERSION
    assert check.version_for("general") == check.GENERAL_VERSION != check.CHECK_VERSION
    assert check.profile_of(None) == "anime" and check.profile_of("") == "anime"
    assert check.profile_of("general") == "general"
    assert check.profile_of("bogus") is None

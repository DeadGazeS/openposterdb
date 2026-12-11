package services

import (
	"testing"
	"time"
)

// Episodes TMDB doesn't have carry no TMDB show/season/episode; their ratings
// used to share the key "0/episode/S0E0", so one episode showed another's.
func TestRatingsCacheKey_NonTMDBEpisodesByIMDbID(t *testing.T) {
	a, b := "tt0000101", "tt0000202"
	ka := ratingsCacheKey(RatingsQuery{MediaType: "episode", IMDbID: &a})
	kb := ratingsCacheKey(RatingsQuery{MediaType: "episode", IMDbID: &b})
	if ka == kb {
		t.Fatalf("two non-TMDB episodes share ratings key %q", ka)
	}
	// TMDB episodes keep their show/season/episode key.
	if k := ratingsCacheKey(RatingsQuery{MediaType: "episode", EpisodeShowTMDbID: 7, EpisodeSeason: 1, EpisodeEpisode: 2, IMDbID: &a}); k != "7/episode/S1E2" {
		t.Fatalf("TMDB episode key = %q", k)
	}
}

// A title purge clears an episode resolved under TheTVDB numbering: its ID
// cache entry (keyed with the numbering) and the ratings it points to, for
// TMDB and non-TMDB episodes alike.
func TestTitlePurge_EpisodeUnderTVDBNumbering(t *testing.T) {
	clients := IDClients{EpisodeNumbering: "tvdb-dvd", SeasonsRenumbered: true}
	idValue := "episode-tt0081961-S38E1"
	own := "tt9000001"
	cases := map[string]*ResolvedID{
		"in TMDB":     {MediaType: MediaTypeEpisode, Episode: &EpisodeInfo{InTMDB: true, ShowTMDbID: 5, SeasonNumber: 38, EpisodeNumber: 1}},
		"not in TMDB": {MediaType: MediaTypeEpisode, IMDbID: &own, Episode: &EpisodeInfo{ShowTVDBID: 9}},
	}
	for name, r := range cases {
		t.Run(name, func(t *testing.T) {
			ids := NewMemCache(0, 100, time.Hour, 0)
			ratings := NewMemCache(0, 100, time.Hour, 0)
			idKey := IDCacheKey("imdb", idValue, clients)
			ids.Set(idKey, idEntry{resolved: r}, 1)
			q := RatingsQuery{MediaType: "episode", IMDbID: r.IMDbID}
			if r.Episode.InTMDB {
				q.EpisodeShowTMDbID, q.EpisodeSeason, q.EpisodeEpisode = 5, 38, 1
			}
			rk := ratingsCacheKey(q)
			ratings.Set(rk, "cached", 1)

			InvalidateTitleRatings(ids, ratings, "imdb", idValue)
			ids.DeleteTitle("imdb/" + idValue)
			if _, ok := ratings.Get(rk); ok {
				t.Error("ratings survived the purge")
			}
			if _, ok := ids.Get(idKey); ok {
				t.Errorf("ID cache entry %q survived the purge", idKey)
			}
		})
	}
}

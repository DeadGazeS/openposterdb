package services

import "testing"

func TestTmdbMainImageInLang(t *testing.T) {
	en, ja, us := "en", "ja", "US"
	main := "/m.jpg"
	images := []TmdbImage{
		{FilePath: "/x.jpg", Iso639_1: &en, VoteAverage: 9},
		{FilePath: main, Iso639_1: &en, Iso3166_1: &us},
	}
	cases := []struct {
		name string
		imgs []TmdbImage
		main *string
		lang string
		want string
	}{
		{"main tagged with the language", images, &main, "en", main},
		{"region matches", images, &main, "en-US", main},
		{"region differs", images, &main, "en-GB", ""},
		{"other language", images, &main, "ja", ""},
		{"no main path", images, nil, "en", ""},
		{"main not in the list", []TmdbImage{{FilePath: "/x.jpg", Iso639_1: &ja}}, &main, "en", ""},
		{"untagged main", []TmdbImage{{FilePath: main}}, &main, "en", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := TmdbMainImageInLang(c.imgs, c.main, c.lang)
			if (got == nil && c.want != "") || (got != nil && got.FilePath != c.want) {
				t.Fatalf("got %+v, want %q", got, c.want)
			}
		})
	}
}

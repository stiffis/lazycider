package cider

import (
	"strings"

	"github.com/stiffis/lazycider/internal/music"
)

type kindKey struct {
	kind   music.Kind
	origin music.Origin
}

var kindNames = []struct {
	name string
	key  kindKey
}{
	{"songs", kindKey{music.KindSong, music.OriginCatalog}},
	{"library-songs", kindKey{music.KindSong, music.OriginLibrary}},
	{"albums", kindKey{music.KindAlbum, music.OriginCatalog}},
	{"library-albums", kindKey{music.KindAlbum, music.OriginLibrary}},
	{"artists", kindKey{music.KindArtist, music.OriginCatalog}},
	{"library-artists", kindKey{music.KindArtist, music.OriginLibrary}},
	{"playlists", kindKey{music.KindPlaylist, music.OriginCatalog}},
	{"library-playlists", kindKey{music.KindPlaylist, music.OriginLibrary}},
	{"music-videos", kindKey{music.KindVideo, music.OriginCatalog}},
	{"library-music-videos", kindKey{music.KindVideo, music.OriginLibrary}},
	{"stations", kindKey{music.KindStation, music.OriginCatalog}},
}

func kindOf(typ string) (kindKey, bool) {
	typ = strings.TrimSpace(typ)
	for _, k := range kindNames {
		if k.name == typ {
			return k.key, true
		}
	}
	return kindKey{}, false
}

func typeName(ref music.ItemRef) (string, bool) {
	key := kindKey{ref.Kind, ref.Origin}
	for _, k := range kindNames {
		if k.key == key {
			return k.name, true
		}
	}
	return "", false
}

func refFor(typ, id string) music.ItemRef {
	key, ok := kindOf(typ)
	if !ok {
		return music.ItemRef{Kind: music.KindUnknown, Origin: music.OriginCatalog, ID: strings.TrimSpace(id)}
	}
	return music.ItemRef{Kind: key.kind, Origin: key.origin, ID: strings.TrimSpace(id)}
}

func songRef(id string) music.ItemRef {
	id = strings.TrimSpace(id)
	if strings.HasPrefix(id, "i.") {
		return music.ItemRef{Kind: music.KindSong, Origin: music.OriginLibrary, ID: id}
	}
	return music.ItemRef{Kind: music.KindSong, Origin: music.OriginCatalog, ID: id}
}

func playable(k music.Kind) bool {
	switch k {
	case music.KindSong, music.KindAlbum, music.KindPlaylist, music.KindVideo, music.KindStation:
		return true
	}
	return false
}

func validID(id string) bool {
	if id == "" || len(id) > 256 || strings.TrimSpace(id) != id {
		return false
	}
	for i := 0; i < len(id); i++ {
		if c := id[i]; c < 0x20 || c == 0x7f {
			return false
		}
	}
	return true
}

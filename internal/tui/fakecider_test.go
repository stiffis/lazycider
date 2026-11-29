package tui_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
)

const net03Typed = true

const (
	nowPlayingList  = 1
	nowPlayingIndex = 3
	nowPlayingPosS  = 42.0
	nowPlayingDurMS = 263000
)

type fakeCider struct {
	base        string
	token       string
	hostile     bool
	echoHeaders bool
	mu          sync.Mutex
	served      int
	counts      map[string]int
	unknown     []string
	art         map[string][]byte
}

func newFakeCider(base string) *fakeCider {
	return &fakeCider{base: base, token: fakeToken, counts: make(map[string]int), art: make(map[string][]byte)}
}

func (f *fakeCider) count(key string) {
	f.mu.Lock()
	f.counts[key]++
	f.mu.Unlock()
}

func (f *fakeCider) miss(key string) {
	f.mu.Lock()
	f.unknown = append(f.unknown, key)
	f.mu.Unlock()
}

func (f *fakeCider) snapshot() map[string]int {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make(map[string]int, len(f.counts))
	for k, v := range f.counts {
		out[k] = v
	}
	return out
}

func (f *fakeCider) servedCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.served
}

func (f *fakeCider) unknownRequests() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.unknown...)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	b, err := json.Marshal(v)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = w.Write(b)
}

func (f *fakeCider) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.served++
	f.mu.Unlock()
	path := r.URL.Path
	if r.Method == http.MethodGet && strings.HasPrefix(path, "/artwork/") {
		f.count("GET /artwork")
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write(f.artwork(path))
		return
	}
	if f.echoHeaders && path == "/api/v1/amapi/run-v3" {
		f.count(r.Method + " " + path + " (echo)")
		w.WriteHeader(http.StatusUnauthorized)
		_ = r.Header.Write(w)
		return
	}
	if r.Header.Get("apptoken") != f.token {
		f.count(r.Method + " " + path + " (unauthorized)")
		writeJSON(w, http.StatusForbidden, map[string]any{"error": "unauthorized"})
		return
	}
	if f.hostile {
		w = &hostileWriter{ResponseWriter: w}
	}
	switch {
	case r.Method == http.MethodGet && path == "/api/v1/playback/now-playing":
		f.count("GET " + path)
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "info": f.nowPlayingInfo()})
	case r.Method == http.MethodGet && path == "/api/v1/playback/is-playing":
		f.count("GET " + path)
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "is_playing": true})
	case r.Method == http.MethodGet && path == "/api/v1/playback/autoplay":
		f.count("GET " + path)
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "value": true})
	case r.Method == http.MethodGet && (path == "/api/v1/playback/shuffle-mode" || path == "/api/v1/playback/repeat-mode"):
		f.count("GET " + path)
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "value": 0})
	case r.Method == http.MethodGet && path == "/api/v1/playback/volume":
		f.count("GET " + path)
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "volume": 0.65})
	case r.Method == http.MethodGet && path == "/api/v1/playback/queue":
		f.count("GET " + path)
		writeJSON(w, http.StatusOK, f.queue())
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/api/v1/lyrics/"):
		f.count("GET /api/v1/lyrics")
		id := strings.TrimPrefix(path, "/api/v1/lyrics/")
		if id != trackID(nowPlayingList, nowPlayingIndex) {
			writeJSON(w, http.StatusNotFound, map[string]any{"error": "lyrics not found"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "lyrics": syncedLyrics()})
	case r.Method == http.MethodPost && path == "/api/v1/amapi/run-v3":
		var payload struct {
			Path string `json:"path"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		u, err := url.Parse(payload.Path)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error()})
			return
		}
		f.count("run-v3 " + routeShape(u.Path))
		if f.hostile && u.Path == "/v1/me/library/playlists/"+playlistID(hostileFailingPlaylist)+"/tracks" {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = io.WriteString(w, "HX-ERROR "+hostileFixture+" end")
			return
		}
		status, body := f.runV3(u)
		if status != http.StatusOK {
			f.miss("run-v3 " + payload.Path)
		}
		writeJSON(w, status, body)
	case r.Method == http.MethodPost && strings.HasPrefix(path, "/api/v1/playback/"):
		f.count("POST " + path)
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
	default:
		f.count(r.Method + " " + path + " (unknown)")
		f.miss(r.Method + " " + path)
		writeJSON(w, http.StatusNotFound, map[string]any{"error": "not found"})
	}
}

func routeShape(p string) string {
	parts := strings.Split(p, "/")
	for i := range parts {
		if i > 0 && (parts[i-1] == "playlists" || parts[i-1] == "albums" || parts[i-1] == "artists") {
			parts[i] = "{id}"
		}
	}
	return strings.Join(parts, "/")
}

func (f *fakeCider) runV3(u *url.URL) (int, any) {
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	resource := func(rows []map[string]any) (int, any) {
		return http.StatusOK, map[string]any{"data": map[string]any{"data": rows}}
	}
	switch {
	case u.Path == "/v1/me/storefront":
		return resource([]map[string]any{{"id": "us", "type": "storefronts"}})
	case u.Path == "/v1/me/library/playlists":
		return resource(f.libraryPlaylists())
	case len(parts) == 6 && parts[0] == "v1" && parts[1] == "me" && parts[3] == "playlists" && parts[5] == "tracks":
		n, ok := playlistNumber(parts[4])
		if !ok {
			return http.StatusNotFound, map[string]any{"errors": []any{map[string]any{"status": "404"}}}
		}
		return resource(f.playlistTracks(n))
	case u.Path == "/v1/me/library/search":
		return http.StatusOK, map[string]any{"data": map[string]any{"results": map[string]any{
			"library-songs": map[string]any{"data": f.librarySearchSongs()},
		}}}
	case len(parts) == 4 && parts[1] == "catalog" && parts[3] == "search":
		return http.StatusOK, map[string]any{"data": map[string]any{"results": f.catalogSearch()}}
	case len(parts) >= 5 && parts[1] == "catalog":
		return f.catalogResource(parts[3], parts[4], strings.Join(parts[5:], "/"), resource)
	}
	return http.StatusNotFound, map[string]any{"errors": []any{map[string]any{"status": "404"}}}
}

func (f *fakeCider) catalogResource(kind, id, rest string, resource func([]map[string]any) (int, any)) (int, any) {
	notFound := map[string]any{"errors": []any{map[string]any{"status": "404"}}}
	switch kind {
	case "albums":
		al, ok := catalogAlbumByID(id)
		if !ok {
			return http.StatusNotFound, notFound
		}
		switch rest {
		case "":
			return resource([]map[string]any{{"id": al.id, "type": "albums", "attributes": map[string]any{
				"name": al.name, "artistName": al.artist, "url": "https://music.apple.com/us/album/" + al.id,
				"artwork": f.artworkRef("album", al.id), "trackCount": len(al.tracks),
			}}})
		case "tracks":
			rows := make([]map[string]any, 0, len(al.tracks))
			for i, title := range al.tracks {
				id := fmt.Sprintf("%s%02d", al.id, i+1)
				rows = append(rows, f.song(id, "songs", title, al.artist, al.name, int64(170000+i*13000), true))
			}
			return resource(rows)
		}
	case "artists":
		ar, ok := catalogArtistByID(id)
		if !ok {
			return http.StatusNotFound, notFound
		}
		switch rest {
		case "":
			return resource([]map[string]any{{"id": ar.id, "type": "artists", "attributes": map[string]any{
				"name": ar.name, "genreNames": []string{ar.genre}, "url": "https://music.apple.com/us/artist/" + ar.id,
				"artwork": f.artworkRef("artist", ar.id),
			}}})
		case "view/top-songs":
			rows := make([]map[string]any, 0, len(ar.top))
			for i, title := range ar.top {
				id := fmt.Sprintf("%s%02d", ar.id, i+1)
				rows = append(rows, f.song(id, "songs", title, ar.name, ar.name+" Essentials", int64(190000+i*7000), true))
			}
			return resource(rows)
		}
	case "playlists":
		pl, ok := catalogPlaylistByID(id)
		if !ok {
			return http.StatusNotFound, notFound
		}
		switch rest {
		case "":
			return resource([]map[string]any{{"id": pl.id, "type": "playlists", "attributes": map[string]any{
				"name": pl.name, "curatorName": pl.curator, "url": "https://music.apple.com/us/playlist/" + pl.id,
				"artwork": f.artworkRef("catalog-playlist", pl.id),
			}}})
		case "tracks":
			rows := make([]map[string]any, 0, 12)
			for j := 1; j <= 12; j++ {
				id := fmt.Sprintf("%s.%02d", pl.id, j)
				rows = append(rows, f.song(id, "songs", trackTitle(7, j), trackArtist(7, j), trackAlbum(7, j), trackDuration(7, j), true))
			}
			return resource(rows)
		}
	}
	return http.StatusNotFound, notFound
}

func (f *fakeCider) artworkRef(kind, id string) map[string]any {
	return map[string]any{"url": f.base + "/artwork/" + kind + "/" + url.PathEscape(id) + "/{w}x{h}bb.{f}", "width": 600, "height": 600}
}

func (f *fakeCider) song(id, typ, name, artist, album string, durMS int64, catalog bool) map[string]any {
	attrs := map[string]any{
		"name": name, "artistName": artist, "albumName": album, "durationInMillis": durMS,
		"playParams": map[string]any{"id": id, "kind": "song"}, "artwork": f.artworkRef("song", id),
	}
	if catalog {
		attrs["url"] = "https://music.apple.com/us/song/" + id
	}
	return map[string]any{"id": id, "type": typ, "attributes": attrs}
}

var playlistNames = []string{
	"Favoritos ★", "深夜の散歩", "東京ナイトドライブ", "서울 시티팝", "Café con leche",
	"Ñandú cumbia", "Ελληνικό καλοκαίρι", "Русский рок", "中文流行 精选", "Lo-fi para estudiar",
	"Huayno de Huancayo", "Música criolla", "City pop 80s", "🌙 Noche tranquila", "Rock en español",
	"Jazz ・ ジャズ", "Synthwave ▲", "Bossa nova", "Clásicos de los 70", "Anime OST アニメ",
	"K-pop 케이팝", "Indie peruano", "Chicha psicodélica", "Ｖａｐｏｒｗａｖｅ 全角", "Música para programar",
	"Baladas", "Salsa brava", "Ambient 環境音楽", "A very long playlist name that has to be truncated in narrow layouts", "Último",
}

var songTitles = []string{
	"Plastic Love", "真夜中のドア〜Stay With Me", "Ride on Time", "夜に駆ける", "Mr. Blue Sky",
	"La flor de la canela", "El cóndor pasa", "Bésame mucho", "Sweet Memories", "Fly-Day Chinatown",
	"Midnight Pretenders", "September", "4:00 A.M.", "Telephone Number", "青い珊瑚礁",
	"Septiembre en el valle del Mantaro, una canción muy larga para probar el truncado", "Un año de amor", "Água de beber", "Песня о тревожной молодости", "사랑하기 때문에",
}

var songArtists = []string{
	"Mariya Takeuchi", "Miki Matsubara", "Tatsuro Yamashita", "YOASOBI", "Electric Light Orchestra",
	"Chabuca Granda", "Daniel Alomía Robles", "Consuelo Velázquez", "Seiko Matsuda", "Junko Ohashi",
	"Tomoko Aran", "Earth, Wind & Fire", "Taeko Ohnuki", "Los Shapis", "Antônio Carlos Jobim", "유재하",
}

var songAlbums = []string{
	"Variety", "Pocket Park", "Ride on Time", "THE BOOK", "Out of the Blue",
	"Lo mejor de Chabuca", "Folklore andino", "Boleros eternos", "Canary", "Magical",
	"Fuyu-kukan", "I Am", "Sunshower", "Chicha de oro", "Wave", "사랑하기 때문에",
}

func playlistID(n int) string { return fmt.Sprintf("p.%04d", n) }

func playlistNumber(id string) (int, bool) {
	var n int
	if _, err := fmt.Sscanf(id, "p.%04d", &n); err != nil || n < 1 || n > len(playlistNames) {
		return 0, false
	}
	return n, true
}

func playlistTrackCount(n int) int {
	if n == nowPlayingList {
		return 64
	}
	return 6 + (n*11)%50
}

func trackID(list, j int) string      { return fmt.Sprintf("i.P%02dT%03d", list, j) }
func trackTitle(list, j int) string   { return songTitles[(list*7+j*3)%len(songTitles)] }
func trackArtist(list, j int) string  { return songArtists[(list*5+j)%len(songArtists)] }
func trackAlbum(list, j int) string   { return songAlbums[(list*3+j*2)%len(songAlbums)] }
func trackDuration(list, j int) int64 { return int64(150000 + ((list*37+j*53)%180)*1000) }

func (f *fakeCider) libraryPlaylists() []map[string]any {
	rows := make([]map[string]any, 0, len(playlistNames))
	for i, name := range playlistNames {
		id := playlistID(i + 1)
		rows = append(rows, map[string]any{"id": id, "type": "library-playlists", "attributes": map[string]any{
			"name": name, "canEdit": true, "artwork": f.artworkRef("playlist", id),
			"url": "https://music.apple.com/library/playlist/" + id,
		}})
	}
	return rows
}

func (f *fakeCider) playlistTracks(n int) []map[string]any {
	count := playlistTrackCount(n)
	rows := make([]map[string]any, 0, count)
	for j := 1; j <= count; j++ {
		dur := trackDuration(n, j)
		if n == nowPlayingList && j == nowPlayingIndex {
			dur = nowPlayingDurMS
		}
		rows = append(rows, f.song(trackID(n, j), "library-songs", trackTitle(n, j), trackArtist(n, j), trackAlbum(n, j), dur, false))
	}
	return rows
}

func (f *fakeCider) nowPlayingInfo() map[string]any {
	id := trackID(nowPlayingList, nowPlayingIndex)
	return map[string]any{
		"name": trackTitle(nowPlayingList, nowPlayingIndex), "artistName": trackArtist(nowPlayingList, nowPlayingIndex),
		"albumName": trackAlbum(nowPlayingList, nowPlayingIndex), "durationInMillis": nowPlayingDurMS,
		"currentPlaybackTime": nowPlayingPosS, "remainingTime": float64(nowPlayingDurMS)/1000 - nowPlayingPosS,
		"shuffleMode": 0, "repeatMode": 0, "inLibrary": true,
		"playParams": map[string]any{"id": id, "kind": "song"}, "artwork": f.artworkRef("song", id),
	}
}

func (f *fakeCider) queue() []map[string]any {
	rows := make([]map[string]any, 0, 14)
	for j := 1; j <= 14; j++ {
		row := f.song(trackID(nowPlayingList, j), "song", trackTitle(nowPlayingList, j), trackArtist(nowPlayingList, j), trackAlbum(nowPlayingList, j), trackDuration(nowPlayingList, j), false)
		state := 0
		if j == nowPlayingIndex {
			state = 2
		}
		row["_state"] = map[string]any{"current": state}
		rows = append(rows, row)
	}
	return rows
}

var lyricPhrases = []string{
	"Luces de neón sobre la avenida",
	"真夜中のドアをたたき",
	"帰らないでと泣いた",
	"Tus pasos se pierden en la lluvia",
	"",
	"Stay with me, stay with me tonight, hasta que salga el sol sobre el valle del Mantaro",
	"Quédate un poco más",
	"街の灯りが滲んでいく",
	"Cada canción me trae de vuelta a ti",
	"No sé si fue un sueño",
}

func syncedLyrics() string {
	var b strings.Builder
	b.WriteString("[ar:" + trackArtist(nowPlayingList, nowPlayingIndex) + "]\n")
	b.WriteString("[ti:" + trackTitle(nowPlayingList, nowPlayingIndex) + "]\n")
	for k := 0; k < 40; k++ {
		at := 8 + 4*k
		fmt.Fprintf(&b, "[%02d:%02d.00]%s\n", at/60, at%60, lyricPhrases[k%len(lyricPhrases)])
	}
	return b.String()
}

func (f *fakeCider) librarySearchSongs() []map[string]any {
	return []map[string]any{
		f.song("i.LIB001", "library-songs", "Tokyo Nights", "Digital Daggers", "Tokyo Nights", 214000, false),
		f.song("i.LIB002", "library-songs", "東京は夜の七時", "Pizzicato Five", "Made in USA", 247000, false),
	}
}

type catalogAlbum struct {
	id, name, artist string
	tracks           []string
}

type catalogArtist struct {
	id, name, genre string
	top             []string
}

type catalogPlaylist struct {
	id, name, curator string
}

var catalogAlbums = []catalogAlbum{
	{"400001", "教育", "東京事変", []string{"林檎の唄", "群青日和", "入水願い", "サービス", "駅前", "現実に於て", "現実を嗤う", "クロール", "夢のあと", "母国情緒", "顔", "御祭騒ぎ"}},
	{"400002", "Tokyo Love Hotel EP", "Rina Sawayama", []string{"Tokyo Love Hotel", "Chosen Family", "Akasaka Sad"}},
}

var catalogArtists = []catalogArtist{
	{"300001", "東京事変", "J-Pop", []string{"群青日和", "修羅場", "能動的三分間", "閃光少女", "遭難"}},
	{"300002", "Tokyo Ska Paradise Orchestra", "Ska", []string{"Down Beat Stomp", "Monster Rock", "Paradise Has No Border"}},
}

var catalogPlaylists = []catalogPlaylist{
	{"pl.0001", "Tokyo Essentials", "Apple Music J-Pop"},
	{"pl.0002", "Ciudad de Tokio", "Apple Music Latino"},
}

func catalogAlbumByID(id string) (catalogAlbum, bool) {
	for _, a := range catalogAlbums {
		if a.id == id {
			return a, true
		}
	}
	return catalogAlbum{}, false
}

func catalogArtistByID(id string) (catalogArtist, bool) {
	for _, a := range catalogArtists {
		if a.id == id {
			return a, true
		}
	}
	return catalogArtist{}, false
}

func catalogPlaylistByID(id string) (catalogPlaylist, bool) {
	for _, p := range catalogPlaylists {
		if p.id == id {
			return p, true
		}
	}
	return catalogPlaylist{}, false
}

func (f *fakeCider) catalogSearch() map[string]any {
	songs := []map[string]any{
		f.song("1600001", "songs", "Tokyo Drift (Fast & Furious)", "Teriyaki Boyz", "The Fast and the Furious: Tokyo Drift", 254000, true),
		f.song("1600002", "songs", "東京フラッシュ", "Vaundy", "strobo", 252000, true),
		f.song("1600003", "songs", "Tokyo Girl", "Ataraxia", "Tokyo Girl", 198000, true),
	}
	artists := make([]map[string]any, 0, len(catalogArtists))
	for _, a := range catalogArtists {
		artists = append(artists, map[string]any{"id": a.id, "type": "artists", "attributes": map[string]any{
			"name": a.name, "genreNames": []string{a.genre}, "url": "https://music.apple.com/us/artist/" + a.id, "artwork": f.artworkRef("artist", a.id),
		}})
	}
	albums := make([]map[string]any, 0, len(catalogAlbums))
	for _, a := range catalogAlbums {
		albums = append(albums, map[string]any{"id": a.id, "type": "albums", "attributes": map[string]any{
			"name": a.name, "artistName": a.artist, "url": "https://music.apple.com/us/album/" + a.id, "artwork": f.artworkRef("album", a.id),
		}})
	}
	playlists := make([]map[string]any, 0, len(catalogPlaylists))
	for _, p := range catalogPlaylists {
		playlists = append(playlists, map[string]any{"id": p.id, "type": "playlists", "attributes": map[string]any{
			"name": p.name, "curatorName": p.curator, "url": "https://music.apple.com/us/playlist/" + p.id, "artwork": f.artworkRef("catalog-playlist", p.id),
		}})
	}
	return map[string]any{
		"songs":     map[string]any{"data": songs},
		"artists":   map[string]any{"data": artists},
		"albums":    map[string]any{"data": albums},
		"playlists": map[string]any{"data": playlists},
	}
}

func (f *fakeCider) artwork(path string) []byte {
	f.mu.Lock()
	defer f.mu.Unlock()
	if b, ok := f.art[path]; ok {
		return b
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(path))
	seed := h.Sum32()
	c1 := color.NRGBA{uint8(seed), uint8(seed >> 8), uint8(seed >> 16), 255}
	c2 := color.NRGBA{255 - c1.R, 255 - c1.G, 255 - c1.B, 255}
	img := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for y := 0; y < 64; y++ {
		for x := 0; x < 64; x++ {
			if (x/16+y/16)%2 == 0 {
				img.SetNRGBA(x, y, c1)
			} else {
				img.SetNRGBA(x, y, c2)
			}
		}
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	f.art[path] = buf.Bytes()
	return f.art[path]
}

const (
	hostileFixture         = "\x01\x02\x7f\u009b31m\x1b]52;c;SGVsbG8=\x07\x1bP+q544e\x1b\\\x1b_Ga=T,f=100,i=7;AAAA\x1b\\\x07\r‮⁦\U0010eeee\U0010eeee" + "é́́́́́" + "\tTAB\nNL"
	hostileFailingPlaylist = 2
	hostileLongTitle       = 10 << 10
)

var hostileKeys = map[string]bool{"name": true, "artistName": true, "albumName": true, "curatorName": true, "genreNames": true, "url": true}

type hostileWriter struct {
	http.ResponseWriter
}

func (h *hostileWriter) Write(b []byte) (int, error) {
	var v any
	if json.Unmarshal(b, &v) != nil {
		return h.ResponseWriter.Write(b)
	}
	out, err := json.Marshal(hostileValue("", v))
	if err != nil {
		return 0, err
	}
	if _, err := h.ResponseWriter.Write(out); err != nil {
		return 0, err
	}
	return len(b), nil
}

func hostileString(key, s string) string {
	marked := "HX-" + key + " " + s + hostileFixture + " end"
	if key == "info.name" {
		marked += strings.Repeat("長", hostileLongTitle/3)
	}
	return marked
}

func hostileLyrics(doc string) string {
	lines := strings.Split(doc, "\n")
	for i, l := range lines {
		if l != "" {
			lines[i] = l + " HX-LYRIC" + hostileFixture
		}
	}
	return strings.Join(lines, "\n")
}

func hostileValue(key string, v any) any {
	switch x := v.(type) {
	case map[string]any:
		for k, val := range x {
			if lyrics, ok := val.(string); ok && k == "lyrics" {
				x[k] = hostileLyrics(lyrics)
				continue
			}
			child := k
			if key == "info" {
				child = "info." + k
			}
			x[k] = hostileValue(child, val)
		}
	case []any:
		for i := range x {
			x[i] = hostileValue(key, x[i])
		}
	case string:
		if hostileKeys[strings.TrimPrefix(key, "info.")] {
			return hostileString(key, x)
		}
	}
	return v
}

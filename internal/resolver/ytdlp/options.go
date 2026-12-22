package ytdlp

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Options is the user-configurable part of a yt-dlp invocation: the variant a
// task downloads, format selection, subtitles, output name and playlist
// handling. Backend.Options supplies it per task, so this package does not
// import internal/settings.
//
// The zero value reproduces the plain behaviour: no -f, no subtitle flags,
// %(title)s.%(ext)s and --no-playlist.
type Options struct {
	// Variant is which of the source's forms this task downloads; the zero
	// value is VariantVideo.
	Variant      Variant `json:"variant"`
	Quality      Quality `json:"quality"`
	CustomFormat string  `json:"customFormat"`
	// VideoFormat is the container a video row asks for where it picked no
	// track or format of its own: "mp4" and "webm" prefer tracks in that
	// container and keep the merge in it, while "mkv" and "best" take the best
	// tracks whatever their container and merge them into mkv. A custom
	// selector already says everything a container would, so it ignores this.
	VideoFormat string `json:"videoFormat"`
	// VideoPick is one track a video row picked from its probe (see
	// VideoTracks), or a host preset's container and cap the probe has not
	// resolved yet (see ResolveVideoPick). It takes precedence over Quality.
	// It is a task's own choice and never an instance default, so it has no
	// settings key.
	VideoPick string `json:"-"`
	// AudioFormat is the audio row's format ("mp3", "aac", "opus", or "best"
	// for whatever the best track is), read only for VariantAudio. A track in
	// that format is copied, and a source without one is converted to it.
	AudioFormat string `json:"audioFormat"`
	// AudioTrack is one track an audio row picked from its probe (see
	// AudioTracks), copied as it is instead of converted to AudioFormat. Like
	// VideoPick it has no settings key.
	AudioTrack string `json:"-"`
	// NameTag is what a video row writes beside the height in its file name
	// (see NameTag). Like VideoPick it has no settings key.
	NameTag string `json:"-"`
	// SideTag is the task ID a thumbnail, subtitle or description row puts in
	// its file name (see SideMark). Like VideoPick it has no settings key.
	SideTag string `json:"-"`
	// AudioBitrate is the --audio-quality target in kbit/s ("192"), read only
	// for VariantAudio. Empty asks for the best quality, --audio-quality 0. It
	// has no effect on a "best" extract, which copies the source stream.
	AudioBitrate string `json:"audioBitrate"`
	// SubtitleLangs is the --sub-langs value (codes, a pattern like "en.*",
	// or "all"); empty means DefaultSubtitleLangs. The subtitle row and
	// Embed.Subs on the video row share it, so both ask for the same
	// languages.
	SubtitleLangs string `json:"subtitleLangs"`
	// SubtitleAuto adds --write-auto-subs, so a site without a manual track
	// still yields auto-generated captions.
	SubtitleAuto bool `json:"subtitleAuto"`
	// SubtitleStrict fails a subtitle task that wrote no subtitle file. With
	// --no-warnings, yt-dlp's notice about a missing language is hidden and
	// the task would otherwise finish green over an empty folder.
	// AvailableSubtitleLangs keeps such languages off the menu; this covers
	// free text and a source that changed after the probe. It is off by
	// default so upgrades do not start failing existing tasks.
	SubtitleStrict bool `json:"subtitleStrict"`
	// SubtitleFormat is the format a subtitle row asked for: srt or vtt,
	// converted from whatever the host serves, or another as the host serves
	// it ("ttml", or "best" for the host's own pick). Empty converts to srt.
	// Like VideoPick it is a row's own choice and has no settings key.
	SubtitleFormat string `json:"-"`
	// ThumbnailFormat is the picture format a thumbnail row is converted to,
	// one of ThumbnailFormats. Empty converts to jpg. A row's own choice,
	// like VideoPick.
	ThumbnailFormat string `json:"-"`
	// SkipHTML5Embed leaves yt-dlp's html5 embed out of the run, for a page
	// whose probe found more through the generic extractor without it (see
	// probeTitle). Like VideoPick it has no settings key.
	SkipHTML5Embed bool `json:"-"`
	// VideoConvert is the format a video row's file is converted to once it
	// is downloaded, ConvertHEVC or empty for none. A row's own choice, like
	// VideoPick.
	VideoConvert string `json:"-"`
	// ThumbnailAsIs keeps the thumbnail in the format the host serves
	// instead of converting it. A row's own choice, like VideoPick.
	ThumbnailAsIs bool `json:"-"`
	// AudioLang narrows the audio row to one spoken language through a
	// [language^=xx] filter in -f. Auto-dubbed YouTube videos offer several
	// tracks, and bestaudio does not reliably pick the original (see
	// AvailableAudioLangs). Empty applies no filter.
	AudioLang string `json:"audioLang"`
	// Playlist drops --no-playlist, so a playlist URL fetches every entry.
	Playlist bool `json:"playlist"`
	// OutputTemplate is yt-dlp's -o template, joined onto the task's
	// destination directory. Empty uses defaultOutputTemplate.
	OutputTemplate string `json:"outputTemplate"`
	// Music turns the audio row into a tagger: artist, album, title and track
	// metadata, an Artist/Album/NN-Title template and a cover.jpg (see
	// musicArgs). Libraries like Navidrome and Plex group by tags, not file
	// names.
	Music bool `json:"music"`
	// Embed is what gets written into the finished file.
	Embed Embed `json:"embed"`
	// Measure re-reads the finished file with ffprobe.
	Measure Measure `json:"measure"`
	// Live bounds a livestream recording.
	Live Live `json:"live"`
	// SponsorBlock is what the video and audio rows cut out or mark as
	// chapters. A task of a subscription can bring its own.
	SponsorBlock SponsorBlock `json:"sponsorBlock"`
	// Series files a video row as an episode of a show instead of under its
	// title. Like VideoPick it is a task's own choice and has no settings key.
	Series *Series `json:"-"`
}

// Embed is what gets written into the finished file, or for the NFO next to
// it. It applies to the video and audio rows only; the thumbnail, subtitle and
// description rows are the separate-file form of the same wish.
type Embed struct {
	// Metadata is --embed-metadata: title, uploader, date and description in
	// the container's tags, which Jellyfin and Plex read without an NFO.
	Metadata bool `json:"metadata"`
	// Thumbnail is --embed-thumbnail: the cover as an attached picture.
	Thumbnail bool `json:"thumbnail"`
	// Chapters is --embed-chapters: the source's chapter marks as container
	// chapters.
	Chapters bool `json:"chapters"`
	// Subs is --embed-subs: subtitle tracks muxed into the video, in the
	// SubtitleLangs languages. Video row only.
	Subs bool `json:"subs"`
	// SplitChapters is --split-chapters: one extra file per chapter beside
	// the complete one.
	SplitChapters bool `json:"splitChapters"`
	// NFO writes a Kodi/Jellyfin/Plex <movie> NFO next to the finished file,
	// built from yt-dlp's info json (see nfo.go).
	NFO bool `json:"nfo"`
	// Separate keeps a video row's streams apart: the video and the audio as
	// files of their own, with the subtitles and the cover beside them, where
	// otherwise all of it is merged into one file (see apartArgs). Its zero
	// value merges, so a settings file from before it reads as merging.
	Separate bool `json:"separate"`
}

// Measure re-reads the finished file with ffprobe, records runtime,
// resolution, codecs and audio tracks on the task, and warns when the runtime
// falls well short of the announced one. It catches a merge or fragmented
// download that died early while yt-dlp still exited 0.
type Measure struct {
	Enabled bool `json:"enabled"`
	// ShortPercent is the share of the announced runtime, in percent, below
	// which a file counts as short. Sanitize maps anything outside 1..100,
	// including 0, to DefaultShortPercent.
	ShortPercent int `json:"shortPercent"`
	// FailOnShort turns a short file into an error instead of a finished
	// download with a warning.
	FailOnShort bool `json:"failOnShort"`
}

// Live bounds a livestream recording, which otherwise never ends and shows a
// progress bar toward a total nobody knows.
type Live struct {
	// Enabled also gates detection: only then does the progress template
	// carry is_live (see liveProgressTemplate), so with it off the progress
	// format is unchanged.
	Enabled bool `json:"enabled"`
	// FromStart is --live-from-start: record from the stream's beginning.
	// yt-dlp supports it on YouTube only and ignores it for non-live media.
	FromStart bool `json:"fromStart"`
	// MaxMinutes stops the recording after this many minutes, 0 for no
	// limit. A duration rather than a time of day, so the limit means the
	// same whenever the link is pasted; time-of-day rules belong to
	// internal/schedule.
	MaxMinutes int `json:"maxMinutes"`
	// MaxMB stops the recording once this many megabytes have arrived, 0 for
	// no limit. It counts yt-dlp's downloaded_bytes, since the temp fragments
	// on disk do not add up to that number.
	MaxMB int `json:"maxMB"`
}

// DefaultShortPercent is the share of the announced runtime a file must reach.
// Real downloads land slightly short (rounded durations, dropped trailing
// silence, a late live start), while a broken merge is off by half.
const DefaultShortPercent = 90

// Variant is which piece of a yt-dlp resource one task downloads. One link
// yields video, audio, thumbnail, subtitles and description as separate,
// independently kept tasks.
type Variant string

const (
	// VariantVideo is the zero value, so a task without a variant downloads
	// the video.
	VariantVideo       Variant = "video"
	VariantAudio       Variant = "audio"
	VariantThumbnail   Variant = "thumbnail"
	VariantSubtitle    Variant = "subtitle"
	VariantDescription Variant = "description"
)

// Variants lists every variant in menu order, the order internal/app expands
// them in.
func Variants() []Variant {
	return []Variant{VariantVideo, VariantAudio, VariantThumbnail, VariantSubtitle, VariantDescription}
}

func validVariant(v Variant) bool {
	for _, x := range Variants() {
		if x == v {
			return true
		}
	}
	return false
}

// AudioFormats lists the audio formats the settings offer, and a host preset
// where nothing is known of the host (see HostFormats), in menu order. "best"
// keeps the source's codec without transcoding and is the default. An audio
// row offers only what its source carries (see AudioFormatsOf).
func AudioFormats() []string {
	return []string{"best", "aac", "alac", "flac", "mp3", "opus", "vorbis", "wav"}
}

func validAudioFormat(f string) bool {
	for _, x := range AudioFormats() {
		if x == f {
			return true
		}
	}
	return false
}

// AudioBitrates lists the --audio-quality targets offered on the audio row, in
// menu order. "" is the best quality the encoder gives.
func AudioBitrates() []string {
	return []string{"", "64", "96", "128", "160", "192", "256", "320"}
}

func validAudioBitrate(b string) bool {
	for _, x := range AudioBitrates() {
		if x == b {
			return true
		}
	}
	return false
}

// AvailableAudioBitrates drops bitrates above the best audio track the source
// carries, since those only promise more than the source has. maxAbr <= 0
// (nothing probed) returns every bitrate; "" is always kept.
func AvailableAudioBitrates(maxAbr float64) []string {
	all := AudioBitrates()
	if maxAbr <= 0 {
		return all
	}
	out := make([]string, 0, len(all))
	for _, b := range all {
		if b == "" {
			out = append(out, b)
			continue
		}
		n, err := strconv.Atoi(b)
		if err == nil && float64(n) <= maxAbr {
			out = append(out, b)
		}
	}
	return out
}

// HosterPreset is what a person configures once per site (a host string such
// as "youtube.com"): which variants are staged by default, and the format and
// quality the video and audio rows of a new link start with. The probe
// resolves them against what the link carries (ResolveVideoPick,
// ResolveAudioPick).
type HosterPreset struct {
	// Variants lists which of Variants() are staged enabled by default.
	Variants []Variant `json:"variants"`
	// VideoFormat is a container with its codec ("mp4 avc1"), or "best" for
	// whichever yt-dlp prefers.
	VideoFormat string  `json:"videoFormat"`
	Quality     Quality `json:"quality"`
	AudioFormat string  `json:"audioFormat"`
	// AudioBitrate is the bitrate in kbit/s the audio row starts nearest to,
	// empty for the best one. It means nothing with AudioFormat "best".
	AudioBitrate string `json:"audioBitrate"`
}

// DefaultHosterPreset enables all variants for an unconfigured host; staging
// only the video would hide that the other rows exist.
func DefaultHosterPreset() HosterPreset {
	return HosterPreset{Variants: Variants(), VideoFormat: "best", Quality: QualityBest, AudioFormat: "best"}
}

// VideoFormats lists the containers Options.VideoFormat offers, in menu order.
func VideoFormats() []string {
	return []string{"best", "mp4", "mkv", "webm"}
}

// PresetVideoFormats lists the video formats a host preset offers where
// nothing is known of the host (see HostFormats), "best" first: the pairs the
// common sites serve rather than one source's list.
func PresetVideoFormats() []string {
	return []string{"best", "mp4 avc1", "mp4 hevc", "mp4 av1", "webm vp9", "webm av1"}
}

// Sanitize repairs a HosterPreset like Options.Sanitize does, without ever
// failing.
func (p HosterPreset) Sanitize() HosterPreset {
	kept := make([]Variant, 0, len(p.Variants))
	seen := map[Variant]bool{}
	for _, v := range p.Variants {
		if validVariant(v) && !seen[v] {
			kept = append(kept, v)
			seen[v] = true
		}
	}
	p.Variants = kept
	if !IsVideoContainer(p.VideoFormat) {
		p.VideoFormat = "best"
	}
	if !validQuality(p.Quality) || (p.Quality == QualityCustom && p.VideoFormat != "best") {
		// A custom format string already says everything a container would.
		p.Quality = QualityBest
	}
	p.AudioFormat = foldAudioFormat(p.AudioFormat)
	if !validAudioFormat(p.AudioFormat) {
		p.AudioFormat = "best"
	}
	if !validAudioBitrate(p.AudioBitrate) || p.AudioFormat == "best" {
		p.AudioBitrate = ""
	}
	return p
}

// VideoPick is what a new link's video row stores for this preset: the
// quality alone, or the container with the quality as its cap.
func (p HosterPreset) VideoPick() string {
	if !IsVideoContainer(p.VideoFormat) {
		return string(p.Quality)
	}
	if r, ok := ResCap(p.Quality); ok {
		return fmt.Sprintf("%s %dp", p.VideoFormat, r)
	}
	return p.VideoFormat
}

// HasVariant reports whether v is one of this preset's enabled variants.
func (p HosterPreset) HasVariant(v Variant) bool {
	for _, x := range p.Variants {
		if x == v {
			return true
		}
	}
	return false
}

// LinkChoice is what one link is staged with in place of its host's preset,
// as the browser extension's button on a video sends it: the rows to stage,
// the video row's quality cap or one of its tracks (VideoTracks), the audio
// row's format or one of its tracks (AudioTracks) and spoken language, the
// subtitle row's languages and format, and the thumbnail row's format. An
// empty Quality or AudioFormat keeps the preset's, and an empty
// ThumbnailFormat takes the picture as the host serves it.
type LinkChoice struct {
	Variants    []Variant `json:"variants"`
	Quality     Quality   `json:"quality"`
	VideoTrack  string    `json:"videoTrack"`
	AudioFormat string    `json:"audioFormat"`
	// AudioBitrate is what AudioFormat is converted at, "" for the host's.
	AudioBitrate    string   `json:"audioBitrate"`
	AudioTrack      string   `json:"audioTrack"`
	AudioLang       string   `json:"audioLang"`
	SubtitleLangs   []string `json:"subtitleLangs"`
	SubtitleAuto    bool     `json:"subtitleAuto"`
	SubtitleFormat  string   `json:"subtitleFormat"`
	ThumbnailFormat string   `json:"thumbnailFormat"`
	VideoConvert    string   `json:"videoConvert"`
}

// ConvertHEVC is the one conversion a video row offers: its video encoded
// again as HEVC, the audio as it is, in mkv.
const ConvertHEVC = "mkv hevc"

// conversionWord joins a video row's pick and the format it is converted to
// in the pick the row stores: "1080p to mkv hevc".
const conversionWord = " to "

// SplitConversion is a stored video pick's own pick and the format it is
// converted to, "" for none.
func SplitConversion(pick string) (string, string) {
	if p, c, ok := strings.Cut(pick, conversionWord); ok && c == ConvertHEVC {
		return p, c
	}
	return pick, ""
}

// ConvertedPick is the pick a video row stores for pick converted to convert.
func ConvertedPick(pick, convert string) string {
	if pick == "" {
		pick = string(QualityBest)
	}
	return pick + conversionWord + convert
}

// ThumbnailFormats are the picture formats --convert-thumbnails writes. A
// thumbnail row can ask for one of them whatever the host serves.
var ThumbnailFormats = []string{"jpg", "png", "webp"}

// langCode is a language as yt-dlp reports one ("de", "en-orig", "pt-BR"),
// which ends up inside a -f filter and a --sub-langs list.
var langCode = regexp.MustCompile(`^[A-Za-z]{2,3}(-[A-Za-z0-9]{1,8}){0,2}$`)

// Valid reports whether c stages at least one row and names only rows,
// resolutions, tracks, languages and formats a row can be staged with.
func (c LinkChoice) Valid() bool {
	if len(c.Variants) == 0 {
		return false
	}
	for _, v := range c.Variants {
		if !validVariant(v) {
			return false
		}
	}
	if _, capped := ResCap(c.Quality); c.Quality != "" && c.Quality != QualityBest && !capped {
		return false
	}
	if (c.AudioFormat != "" && !validAudioFormat(c.AudioFormat)) || !validAudioBitrate(c.AudioBitrate) {
		return false
	}
	if (c.VideoTrack != "" && !IsVideoTrack(c.VideoTrack)) || (c.AudioTrack != "" && !IsAudioTrack(c.AudioTrack)) {
		return false
	}
	if c.AudioLang != "" && !langCode.MatchString(c.AudioLang) {
		return false
	}
	for _, l := range c.SubtitleLangs {
		if !langCode.MatchString(l) {
			return false
		}
	}
	return (c.SubtitleFormat == "" || keyToken.MatchString(c.SubtitleFormat)) &&
		(c.ThumbnailFormat == "" || keyToken.MatchString(c.ThumbnailFormat)) &&
		(c.VideoConvert == "" || c.VideoConvert == ConvertHEVC)
}

// LinkFormatVideo and LinkFormatAudio are the two formats of a link sent with
// a format of its own that are not a resolution (see FormatChoice).
const (
	LinkFormatVideo = "video"
	LinkFormatAudio = "audio"
)

// FormatChoice is the choice a link's format stands for: LinkFormatVideo for
// the video row alone at its best, LinkFormatAudio for the audio row alone, or
// a resolution such as "1080p" for the video row alone at most that tall.
// False for anything else.
func FormatChoice(format string) (LinkChoice, bool) {
	switch format {
	case LinkFormatVideo:
		return LinkChoice{Variants: []Variant{VariantVideo}, Quality: QualityBest}, true
	case LinkFormatAudio:
		return LinkChoice{Variants: []Variant{VariantAudio}}, true
	}
	if _, ok := ResCap(Quality(format)); !ok {
		return LinkChoice{}, false
	}
	return LinkChoice{Variants: []Variant{VariantVideo}, Quality: Quality(format)}, true
}

// ForChoice is the preset for one link that arrived with a choice of its own.
// The container stays the host's, and so does the audio bitrate unless the
// choice names one.
func (p HosterPreset) ForChoice(c LinkChoice) HosterPreset {
	p.Variants = c.Variants
	if c.Quality != "" {
		p.Quality = c.Quality
	}
	if c.AudioFormat != "" {
		p.AudioFormat = c.AudioFormat
	}
	if c.AudioBitrate != "" {
		p.AudioBitrate = c.AudioBitrate
	}
	return p.Sanitize()
}

// Quality is a format-selector preset offered on the settings page.
type Quality string

const (
	// QualityBest passes no -f, leaving yt-dlp's own selection.
	QualityBest Quality = "best"
	// The ladder covers every resolution the supported sites publish;
	// SourceQualities trims what a source lacks.
	Quality4320p Quality = "4320p"
	Quality2160p Quality = "2160p"
	Quality1440p Quality = "1440p"
	Quality1080p Quality = "1080p"
	Quality720p  Quality = "720p"
	Quality480p  Quality = "480p"
	Quality360p  Quality = "360p"
	Quality240p  Quality = "240p"
	Quality144p  Quality = "144p"
	// QualityAudioOnly is not offered, since the audio row covers it. Sanitize
	// folds a stored value onto QualityBest.
	QualityAudioOnly Quality = "audioOnly"
	// QualityCustom hands CustomFormat to -f verbatim; a value yt-dlp
	// rejects fails like any other yt-dlp error.
	QualityCustom Quality = "custom"
)

// Qualities lists every offered quality in menu order; the menu and the
// validity check share it.
func Qualities() []Quality {
	return []Quality{
		QualityBest, Quality4320p, Quality2160p, Quality1440p, Quality1080p,
		Quality720p, Quality480p, Quality360p, Quality240p, Quality144p, QualityCustom,
	}
}

func validQuality(q Quality) bool {
	for _, x := range Qualities() {
		if x == q {
			return true
		}
	}
	return false
}

var resCaps = map[Quality]int{
	Quality4320p: 4320, Quality2160p: 2160, Quality1440p: 1440, Quality1080p: 1080,
	Quality720p: 720, Quality480p: 480, Quality360p: 360, Quality240p: 240, Quality144p: 144,
}

// ResCap returns the resolution a preset caps at, in the sense of
// FormatEntry.Res, or false for presets without one (QualityBest,
// QualityCustom).
func ResCap(q Quality) (int, bool) {
	r, ok := resCaps[q]
	return r, ok
}

// DefaultSubtitleLangs is the --sub-langs value when no languages are set.
const DefaultSubtitleLangs = "en"

// defaultOutputTemplate is the -o template when none is set.
const defaultOutputTemplate = "%(title)s.%(ext)s"

// SideMark is what a side row with SideTag tag writes after the title until
// its video names it: "Clip.kl-<id>.jpg". Two picks of one video fetch the
// same thumbnail and description, and yt-dlp skips a file whose name is
// already there, so without it only the first pick would get one.
func SideMark(tag string) string { return ".kl-" + tag }

// shown is the name a row shows for a file it wrote: without the side mark,
// and with the quality the finished file will carry (qualityName).
func (o Options) shown(name string) string {
	if o.SideTag == "" {
		return qualityName(name)
	}
	return strings.Replace(name, SideMark(o.SideTag), "", 1)
}

// maxFieldLen bounds the free-text fields against a pathological paste. It is
// a sanity limit, not a security boundary.
const maxFieldLen = 512

// Defaults returns the settings of a fresh install.
func Defaults() Options {
	return Options{}
}

// Sanitize repairs invalid fields instead of refusing them, so one bad field
// never fails a settings save.
func (o Options) Sanitize() Options {
	if !validVariant(o.Variant) {
		o.Variant = VariantVideo
	}
	if !validQuality(o.Quality) {
		o.Quality = QualityBest
	}
	if !slices.Contains(VideoFormats(), o.VideoFormat) {
		o.VideoFormat = "best"
	}
	o.AudioFormat = foldAudioFormat(o.AudioFormat)
	if !validAudioFormat(o.AudioFormat) {
		o.AudioFormat = "best"
	}
	if !validAudioBitrate(o.AudioBitrate) {
		o.AudioBitrate = ""
	}
	if !IsVideoPick(o.VideoPick) {
		o.VideoPick = ""
	}
	if !IsAudioTrack(o.AudioTrack) {
		o.AudioTrack = ""
	}
	o.CustomFormat = clip(strings.TrimSpace(o.CustomFormat))
	o.SubtitleLangs = clip(strings.TrimSpace(o.SubtitleLangs))
	o.AudioLang = sanitizeLangCode(o.AudioLang)
	o.OutputTemplate = sanitizeTemplate(o.OutputTemplate)
	o.Measure = o.Measure.sanitize()
	o.Live = o.Live.sanitize()
	o.SponsorBlock = o.SponsorBlock.Sanitize()
	if o.Series != nil {
		s := o.Series.Sanitize()
		o.Series = &s
	}
	return o
}

// sanitize maps an out-of-range ShortPercent onto the default rather than the
// nearest edge, since 500 is a typo and not a request that nothing ever pass.
func (m Measure) sanitize() Measure {
	if m.ShortPercent < 1 || m.ShortPercent > 100 {
		m.ShortPercent = DefaultShortPercent
	}
	return m
}

// sanitize floors Live's caps at zero (no limit). A negative cap would stop a
// recording on its first progress line.
func (l Live) sanitize() Live {
	if l.MaxMinutes < 0 {
		l.MaxMinutes = 0
	}
	if l.MaxMB < 0 {
		l.MaxMB = 0
	}
	return l
}

// sanitizeLangCode keeps only letters, digits and hyphens, which covers BCP 47
// tags like "de", "pt-BR" and "zh-Hans". Anything else, such as a bracket or
// comma, would break the [language^=...] format filter and fail the whole
// yt-dlp call.
func sanitizeLangCode(s string) string {
	s = strings.TrimSpace(s)
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-':
			b.WriteRune(r)
		}
	}
	return clip(b.String())
}

func clip(s string) string {
	if len(s) > maxFieldLen {
		return s[:maxFieldLen]
	}
	return s
}

// sanitizeTemplate removes ".." components and leading separators, which
// would let the template escape the task's directory once filepath.Join
// cleans it. Subfolders and the rest of yt-dlp's template syntax are left
// alone.
func sanitizeTemplate(s string) string {
	s = clip(strings.TrimSpace(s))
	if s == "" {
		return ""
	}
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == '/' || r == '\\' })
	kept := parts[:0]
	for _, p := range parts {
		if p == ".." || p == "" {
			continue
		}
		kept = append(kept, p)
	}
	if len(kept) == 0 {
		return ""
	}
	return strings.Join(kept, "/")
}

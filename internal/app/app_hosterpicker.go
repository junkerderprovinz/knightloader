package app

import (
	"strings"

	"github.com/junkerderprovinz/knightloader/internal/hostalias"
	"github.com/junkerderprovinz/knightloader/internal/hoster"
	"github.com/junkerderprovinz/knightloader/internal/resolver"
	"github.com/junkerderprovinz/knightloader/internal/resolver/kvs"
	"github.com/junkerderprovinz/knightloader/internal/resolver/xfs"
	"github.com/junkerderprovinz/knightloader/internal/resolver/yetishare"
)

// pickerLeftOut are hosts JD keeps accounts for that keep no files of their
// own: Usenet servers, which have the Usenet card, leech and torrent services,
// a captcha solver, the scripts file sites are built on, JD's test entry and
// sites JD only reads links from.
//
// Entries are bare lower-case hostnames as JD names them, without www.
var pickerLeftOut = map[string]bool{
	"5eurousenet.com": true, "astraweb.com": true, "eweka.nl": true,
	"giganews.com": true, "hitnews.com": true, "iload-usenet.com": true, "maximumusenet.com": true,
	"newsdemon.com": true, "newsgroupdirect.com": true, "newshosting.com": true, "pureusenet.nl": true,
	"sunnyusenet.com": true, "thundernews.com": true, "tweaknews.eu": true, "usenet.farm": true,
	"usenetbucket.com": true, "usenetnow.net": true, "xsnews.nl": true,

	"baixarpremium.net": true, "cboxera.com": true, "conexaomega.com": true, "contasturbo.com": true,
	"linkgen.vip": true, "put.io": true, "rapidox.pl": true, "rapidtraffic.pl": true,
	"seedr.cc": true, "transload.me": true, "world-debrid.com": true, "zbigz.com": true,

	"imagetyperz.com": true,

	"cdnplus.org": true, "fhscript.com": true, "gopro.com": true, "oracle.com": true,
	"workers.dev": true, "xfilesharing.com": true, "xvideosharing.com": true,
}

// pickerDropped are hosts JD keeps accounts for that the picker leaves out
// because a login there buys nothing: yt-dlp takes their media without one,
// anyone may download what they keep, or the site is gone. TakeFile goes
// with every subdomain it runs.
var pickerDropped = map[string]bool{
	"adultempire.com": true, "anime-ultime.net": true, "animeout.xyz": true, "anonzip.com": true,
	"ardmediathek.de": true, "aventertainments.com": true, "bdsmlr.com": true, "bezsms.org": true,
	"bigcamtube.com": true, "byt.su": true, "chomikuj.pl": true, "crockdown.com": true,
	"dailymotion.com": true, "danbooru.donmai.us": true, "datoid.cz": true, "deltabit.co": true,
	"digitalcomicmuseum.com": true, "dosyaupload.com": true, "dr-farfar.net": true,
	"drive.google.com": true, "drive.sgpedia.com": true, "dropbox.com": true, "dropload.io": true,
	"drtuber.com": true, "dz4up1.com": true, "e-hentai.org": true, "embedrise.com": true,
	"eporner.com": true, "epubbooks.com": true, "eroprofile.com": true, "eroticavipclub.com": true,
	"errotica-archives.com": true, "eternaldesire.com": true, "europeup.com": true,
	"f95zone.to": true, "facebook.com": true, "fappic.com": true, "fast2share.com": true,
	"filesmonster.com": true, "filespayout.com": true, "fileupload.pw": true, "firefiles.org": true,
	"flash-files.com": true, "flexy.stream": true, "flickr.com": true, "flyfiles.net": true,
	"freedisc.pl": true, "fsvid.lol": true, "furaffinity.net": true, "gelbooru.com": true,
	"goddessnudes.com": true, "gotporn.com": true, "grabitshare.com": true, "hanime.tv": true,
	"hatfile.com": true, "hd-vk.com": true, "hdbestvd.online": true, "hulkshare.com": true,
	"hypnotube.com": true, "icerbox.biz": true, "imgnova.cc": true,
	"imgs.aventertainments.com": true, "imgur.com": true, "instagram.com": true, "iwara.tv": true,
	"jianguoyun.com": true, "julesjordan.com": true, "khinsider.com": true,
	"livemixtapes.com": true, "makinamania.net": true, "megaload.org": true,
	"metartnetwork.com": true, "metartx.com": true, "miravd.com": true, "mooncloud.site": true,
	"mwdy.cc": true, "my.mail.ru": true, "myfiles.onl": true, "myqloud.org": true,
	"newgrounds.com": true, "nicovideo.jp": true, "obligao.com": true, "ok.ru": true,
	"old-games.com": true, "opendrive.com": true, "osakamotion.net": true,
	"otr.datenkeller.net": true, "pan.baidu.com": true, "parteeey.de": true, "peekvids.com": true,
	"pinterest.com": true, "pixabay.com": true, "playvids.com": true, "pluralsight.com": true,
	"pobieraj.to": true, "porn.com": true, "pornbox.com": true, "pornflip.com": true,
	"pornoid.cz": true, "pornportal.com": true, "powv1deo.cc": true, "prem.link": true,
	"rapidfileshare.net": true, "rapidshare.io": true, "rapidx.cloud": true, "rarefile.net": true,
	"recu.me": true, "reddit.com": true, "repackcloud.com": true, "romhustler.org": true,
	"sankakucomplex.com": true, "save.tv": true, "sdilej.cz": true, "shahid.mbc.net": true,
	"sharing.wtf": true, "shutterstock.com": true, "site-ma.touchmywife.com": true,
	"slideshare.net": true, "soundcloud.com": true, "spankbang.com": true, "spicevids.com": true,
	"streama2z.com": true, "stunning18.com": true, "supervideo.cc": true, "terabytez.org": true,
	"thisvid.com": true, "tiktok.com": true, "transsensual.com": true, "trinimixzone.com": true,
	"tropicshare.com": true, "tube8.com": true, "tumblr.com": true, "turbovid.me": true,
	"up4stream.com": true, "upload.tn": true, "uploadflix.cc": true, "uploadmall.com": true,
	"uploadscloud.com": true, "uptomega.net": true, "uxlo.com": true, "vedbam.xyz": true,
	"veeosync.com": true, "veev.to": true, "video.fc2.com": true, "video.laxd.com": true,
	"videobox.com": true, "vidoza.net": true, "vidzy.org": true, "vk.ru": true, "vsco.co": true,
	"wallhaven.cc": true, "whatboyswant.com": true, "windfiles.com": true, "wipfiles.net": true,
	"worldsex.com": true, "wrzuta.net": true, "wushare.com": true, "x.com": true,
	"zerotolerancefilms.com": true,
}

// droppedFromPicker reports whether the picker leaves host out (see
// pickerDropped).
func droppedFromPicker(host string) bool {
	return pickerDropped[host] || host == "takefile.link" || strings.HasSuffix(host, ".takefile.link")
}

// ownNames name the hosters whose client code carries no name.
var ownNames = map[string]string{
	"alfafile.net":    "Alfafile",
	"filecat.net":     "FileCat",
	"filefactory.com": "FileFactory",
	"filer.net":       "Filer.net",
	"gigapeta.com":    "GigaPeta",
	"hitfile.net":     "Hitfile",
	"icerbox.com":     "Icerbox",
	"k2s.cc":          "Keep2Share",
	"turbobit.net":    "Turbobit",
	"upstore.net":     "Upstore",
	"webshare.cz":     "Webshare.cz",
}

// clientName is the name the client behind res goes by, "" where its code
// has none.
func clientName(res resolver.Resolver, be backend) string {
	if r, ok := res.(xfs.Resolver); ok {
		return r.Site.Name
	}
	if r, ok := res.(yetishare.Resolver); ok {
		return r.Backend.Client().Site().Name
	}
	if hb, ok := be.(*hoster.Backend); ok {
		return hb.Name
	}
	return ""
}

// hosterNames maps every domain of a hoster KnightLoader has a client for to
// the hoster's name. The KVS sites are left out, since their client's name is
// the script's.
func (a *App) hosterNames() map[string]string {
	out := map[string]string{}
	for host, name := range ownNames {
		for _, n := range hostalias.Names(host) {
			out[n] = name
		}
	}
	for _, res := range a.Registry.List() {
		hc, ok := res.(resolver.HosterClient)
		if !ok || res.Info().ID == kvs.ResolverID {
			continue
		}
		name := clientName(res, a.backendFor(res.Info().ID))
		if name == "" {
			continue
		}
		for _, d := range hc.Domains() {
			if strings.HasPrefix(d, "*.") {
				continue
			}
			for _, n := range hostalias.Names(d) {
				out[n] = name
			}
		}
	}
	return out
}

// hostName is what the picker calls host. A subdomain JD keeps apart as a
// host of its own takes the hoster's name and its own.
func hostName(host string, names map[string]string) string {
	if name := names[host]; name != "" {
		return name
	}
	sub, parent, ok := strings.Cut(host, ".")
	if !ok || names[parent] == "" {
		return ""
	}
	// A name of three letters or fewer, such as vip, is an abbreviation.
	if len(sub) <= 3 {
		return names[parent] + " " + strings.ToUpper(sub)
	}
	words := strings.Split(sub, "-")
	for i, w := range words {
		if w != "" {
			words[i] = strings.ToUpper(w[:1]) + w[1:]
		}
	}
	return names[parent] + " " + strings.Join(words, "-")
}

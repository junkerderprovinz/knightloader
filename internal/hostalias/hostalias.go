// Package hostalias maps the alias domains of a file hoster onto the domain the
// hoster is known by, such as rg.to onto rapidgator.net.
//
// JDownloader's host list, the curated login list and some debrid services
// name each hoster once, by one of its domains, while a link may use any
// domain the hoster answers under. The table only needs the hosters people
// link to under a second name. Each entry is taken from the domains
// JDownloader's own plugin for that hoster accepts.
package hostalias

import (
	"slices"
	"strings"
)

var canonical = map[string]string{
	"rg.to":           "rapidgator.net",
	"rapidgator.asia": "rapidgator.net",

	"ul.to":       "uploaded.net",
	"uploaded.to": "uploaded.net",

	"k2s.cc":     "keep2share.cc",
	"keep2s.cc":  "keep2share.cc",
	"k2share.cc": "keep2share.cc",
	"keep2.cc":   "keep2share.cc",

	"fboom.me":    "fileboom.me",
	"publish2.me": "tezfiles.com",

	"katfile.co":     "katfile.com",
	"katfile.biz":    "katfile.com",
	"katfile.space":  "katfile.com",
	"katfile.ws":     "katfile.com",
	"katfile.vip":    "katfile.com",
	"katfile.online": "katfile.com",
	"katfile.cloud":  "katfile.com",

	"clicknupload.link":     "clicknupload.click",
	"clicknupload.to":       "clicknupload.click",
	"clicknupload.cc":       "clicknupload.click",
	"clicknupload.co":       "clicknupload.click",
	"clicknupload.org":      "clicknupload.click",
	"clicknupload.com":      "clicknupload.click",
	"clicknupload.me":       "clicknupload.click",
	"clicknupload.club":     "clicknupload.click",
	"clicknupload.online":   "clicknupload.click",
	"clicknupload.download": "clicknupload.click",
	"clicknupload.vip":      "clicknupload.click",
	"clicknupload.site":     "clicknupload.click",
	"clicknupload.xyz":      "clicknupload.click",
	"clicknupload.one":      "clicknupload.click",
	"clicknupload.name":     "clicknupload.click",
	"clicknupload.space":    "clicknupload.click",
	"clicknupload.cfd":      "clicknupload.click",
	"clickndownload.org":    "clicknupload.click",
	"clickndownload.space":  "clicknupload.click",
	"clickndownload.click":  "clicknupload.click",
	"clickndownload.link":   "clicknupload.click",
	"clickndownload.site":   "clicknupload.click",
	"clickndownload.online": "clicknupload.click",
	"clickndownload.cloud":  "clicknupload.click",
	"clickndownload.cfd":    "clicknupload.click",

	"spaceforfiles.com": "filespace.com",

	"uploadrar.net":       "uploadrar.com",
	"cloud.getpczone.com": "uploadrar.com",

	"dailyuploads.im":  "dailyuploads.net",
	"dailyuploads.io":  "dailyuploads.net",
	"dailyuploads.vip": "dailyuploads.net",

	"novafile.com": "novafile.org",

	"filedot.to":  "filedot.sc",
	"filedot.xyz": "filedot.sc",
	"filedot.st":  "filedot.sc",
	"filedot.top": "filedot.sc",

	"hexupload.net": "hexload.com",
	"hexupload.com": "hexload.com",

	"uploady.to": "uploady.io",

	"up-4ever.org":     "up-4ever.net",
	"up-4ever.com":     "up-4ever.net",
	"upload-4ever.com": "up-4ever.net",
	"up-4.net":         "up-4ever.net",

	"uploadfiles.eu": "modsbase.com",

	"elfile.net": "elitefile.net",

	"downup.space": "downup.me",
	"dwp.la":       "downup.me",

	"mega4upload.com": "mega4upload.net",
	"mega4up.org":     "mega4upload.net",

	"thefileslocker.com": "thefileslocker.net",

	"silkfiles.com": "silkfile.com",

	"lafile.com": "florenfile.com",

	"dsht.link": "daofile.com",

	"classic.filefactory.com": "filefactory.com",

	"goloady.com": "jumploads.com",

	"bzzhr.co": "buzzheavier.com",
	"bzzhr.to": "buzzheavier.com",

	"mixdrop.co":        "mixdrop.ag",
	"mixdrop.to":        "mixdrop.ag",
	"mixdrop.top":       "mixdrop.ag",
	"mixdrop.club":      "mixdrop.ag",
	"mixdrop.sx":        "mixdrop.ag",
	"mixdrop.bz":        "mixdrop.ag",
	"mixdroop.bz":       "mixdrop.ag",
	"mixdroop.co":       "mixdrop.ag",
	"mixdrop.vc":        "mixdrop.ag",
	"mixdrop.ch":        "mixdrop.ag",
	"mixdrop.gl":        "mixdrop.ag",
	"mixdrop.ms":        "mixdrop.ag",
	"mixdrop.is":        "mixdrop.ag",
	"mixdrop.si":        "mixdrop.ag",
	"mixdrop.ps":        "mixdrop.ag",
	"mixdrop.my":        "mixdrop.ag",
	"mixdrop.sn":        "mixdrop.ag",
	"mixdrop.cfd":       "mixdrop.ag",
	"mixdrop.cv":        "mixdrop.ag",
	"mixdrop.vip":       "mixdrop.ag",
	"mixdrop23.net":     "mixdrop.ag",
	"mixdrp.co":         "mixdrop.ag",
	"mixdrp.to":         "mixdrop.ag",
	"mixdrp.click":      "mixdrop.ag",
	"mxdrop.to":         "mixdrop.ag",
	"mxdrop.sx":         "mixdrop.ag",
	"mxdrop.top":        "mixdrop.ag",
	"mxdrop.click":      "mixdrop.ag",
	"m1xdrop.net":       "mixdrop.ag",
	"m1xdrop.com":       "mixdrop.ag",
	"m1xdrop.bz":        "mixdrop.ag",
	"m1xdrop.click":     "mixdrop.ag",
	"miixdrop.net":      "mixdrop.ag",
	"miiixdrop.net":     "mixdrop.ag",
	"miiiixdrop.net":    "mixdrop.ag",
	"miixdrop.com":      "mixdrop.ag",
	"miixdrop.top":      "mixdrop.ag",
	"md3b0j6hj.com":     "mixdrop.ag",
	"mdy48tn97.com":     "mixdrop.ag",
	"mdbekjwqa.pw":      "mixdrop.ag",
	"mdfx9dc8n.net":     "mixdrop.ag",
	"mdzsmutpcvykb.net": "mixdrop.ag",

	"streamtape.cc":         "streamtape.com",
	"streamtape.net":        "streamtape.com",
	"streamtape.to":         "streamtape.com",
	"streamtape.xyz":        "streamtape.com",
	"streamta.pe":           "streamtape.com",
	"streamta.site":         "streamtape.com",
	"strtape.tech":          "streamtape.com",
	"strtape.cloud":         "streamtape.com",
	"strtpe.link":           "streamtape.com",
	"strcloud.in":           "streamtape.com",
	"strcloud.club":         "streamtape.com",
	"strcloud.link":         "streamtape.com",
	"shavetape.cash":        "streamtape.com",
	"streamadblocker.xyz":   "streamtape.com",
	"tapeadvertisement.com": "streamtape.com",
	"watchadsontape.com":    "streamtape.com",
	"advtpe.com":            "streamtape.com",
	"tpead.net":             "streamtape.com",

	"nitro.download": "nitroflare.com",
	"nitroflare.net": "nitroflare.com",

	"ddl.to":     "ddownload.com",
	"mega.co.nz": "mega.nz",

	"turbobit.cc":   "turbobit.net",
	"turb.to":       "turbobit.net",
	"turb.cc":       "turbobit.net",
	"turb.pw":       "turbobit.net",
	"turbo.to":      "turbobit.net",
	"trbt.cc":       "turbobit.net",
	"trbbt.net":     "turbobit.net",
	"turbobif.com":  "turbobit.net",
	"torbobit.net":  "turbobit.net",
	"tourbobit.net": "turbobit.net",
	"turbobita.net": "turbobit.net",
	"turboget.net":  "turbobit.net",
	"wayupload.com": "turbobit.net",

	"hil.to":   "hitfile.net",
	"hitf.to":  "hitfile.net",
	"hitf.cc":  "hitfile.net",
	"htfl.net": "hitfile.net",
	"htfl.to":  "hitfile.net",
	"htfl.cc":  "hitfile.net",

	"alterupload.com": "1fichier.com",
	"cjoint.net":      "1fichier.com",
	"desfichiers.com": "1fichier.com",
	"dfichiers.com":   "1fichier.com",
	"dl4free.com":     "1fichier.com",
	"megadl.fr":       "1fichier.com",
	"mesfichiers.org": "1fichier.com",
	"piecejointe.net": "1fichier.com",
	"pjointe.com":     "1fichier.com",
	"tenvoi.com":      "1fichier.com",

	"bigwarp.io":  "bigwarp.pro",
	"bigwarp.art": "bigwarp.pro",
	"bigwarp.cc":  "bigwarp.pro",

	"luluvdo.com":  "lulustream.com",
	"luluvid.com":  "lulustream.com",
	"lulu.st":      "lulustream.com",
	"lulu0.ovh":    "lulustream.com",
	"luluvdoo.com": "lulustream.com",
	"lulust.com":   "lulustream.com",
	"luluvido.com": "lulustream.com",
	"lplaygo.com":  "lulustream.com",
	"luplaylu.com": "lulustream.com",

	"streamwish.com":   "embedwish.com",
	"streamwish.to":    "embedwish.com",
	"awish.pro":        "embedwish.com",
	"wishembed.pro":    "embedwish.com",
	"vidcloud.top":     "embedwish.com",
	"gdplry.online":    "embedwish.com",
	"jwplayerhls.com":  "embedwish.com",
	"wishonly.site":    "embedwish.com",
	"dwish.pro":        "embedwish.com",
	"cloudwish.xyz":    "embedwish.com",
	"playerwish.com":   "embedwish.com",
	"rapidplayers.com": "embedwish.com",
	"streamhg.com":     "embedwish.com",
	"hlsflex.com":      "embedwish.com",
	"swiftplayers.com": "embedwish.com",
	"ultpreplayer.com": "embedwish.com",
	"recordplay.biz":   "embedwish.com",
	"hgplaycdn.com":    "embedwish.com",
	"hailindihg.com":   "embedwish.com",
	"auvexiug.com":     "embedwish.com",
	"davioad.com":      "embedwish.com",
	"habetar.com":      "embedwish.com",
	"hglink.to":        "embedwish.com",
	"kravaxxa.com":     "embedwish.com",
	"zuvioeb.com":      "embedwish.com",
	"tryzendm.com":     "embedwish.com",
	"yuguaab.com":      "embedwish.com",
	"xenolyzb.com":     "embedwish.com",
	"guxhag.com":       "embedwish.com",
	"dumbalag.com":     "embedwish.com",
	"haxloppd.com":     "embedwish.com",
	"medixiru.com":     "embedwish.com",
	"hgcloud.to":       "embedwish.com",
	"hgplayer.sbs":     "embedwish.com",
	"audinifer.com":    "embedwish.com",
	"vibuxer.com":      "embedwish.com",
	"hanerix.com":      "embedwish.com",
	"masukestin.com":   "embedwish.com",
	"playnixes.com":    "embedwish.com",
	"hglamioz.com":     "embedwish.com",
	"niramirus.com":    "embedwish.com",
	"huntrexus.com":    "embedwish.com",

	"vidhide.com":         "vidhideplus.com",
	"vidhidepro.com":      "vidhideplus.com",
	"vidhidehub.com":      "vidhideplus.com",
	"moflix-stream.click": "vidhideplus.com",
	"javplaya.com":        "vidhideplus.com",
	"filelions.to":        "vidhideplus.com",
	"filelions.com":       "vidhideplus.com",
	"filelions.online":    "vidhideplus.com",
	"filelions.site":      "vidhideplus.com",
	"alions.pro":          "vidhideplus.com",
	"vidhidepre.com":      "vidhideplus.com",
	"dlions.pro":          "vidhideplus.com",
	"playrecord.biz":      "vidhideplus.com",
	"mycloudz.cc":         "vidhideplus.com",
	"nikaplayer.com":      "vidhideplus.com",
	"niikaplayerr.com":    "vidhideplus.com",
	"vidhidefast.com":     "vidhideplus.com",
	"seraphinapl.com":     "vidhideplus.com",
	"taylorplayer.com":    "vidhideplus.com",
	"dinisglows.com":      "vidhideplus.com",
	"dingtezuni.com":      "vidhideplus.com",
	"dintezuvio.com":      "vidhideplus.com",
	"dhtpre.com":          "vidhideplus.com",
	"callistanise.com":    "vidhideplus.com",
	"mivalyo.com":         "vidhideplus.com",
	"minochinos.com":      "vidhideplus.com",
	"morencius.com":       "vidhideplus.com",

	"uqload.is":  "uqload.vc",
	"uqload.bz":  "uqload.vc",
	"uqload.cx":  "uqload.vc",
	"uqload.net": "uqload.vc",
	"uqload.ws":  "uqload.vc",
	"uqload.to":  "uqload.vc",
	"uqload.io":  "uqload.vc",
	"uqload.co":  "uqload.vc",
	"uqload.com": "uqload.vc",
	"uqload.cc":  "uqload.vc",

	"cdnplus.buzz": "cdnplus.org",

	"croea.com":           "imagetwist.com",
	"imageshimage.com":    "imagetwist.com",
	"imagexport.com":      "imagetwist.com",
	"imagenpic.com":       "imagetwist.com",
	"phun.imagetwist.com": "imagetwist.com",

	"cloudvideo.tv": "media.cm",

	"vidmoly.me":  "vidmoly.net",
	"vidmoly.biz": "vidmoly.net",
	"vidmoly.to":  "vidmoly.net",

	"vidroba.com": "vidoba.org",
	"vidoba.net":  "vidoba.org",

	"vtube.to":     "vtube.network",
	"vtplayer.net": "vtube.network",
	"vtbe.to":      "vtube.network",

	"vidspeed.org":  "vidspeed.space",
	"vidspeeds.com": "vidspeed.space",
	"vidspeed.net":  "vidspeed.space",
	"vidspeeds.org": "vidspeed.space",

	"dood.re":       "doodstream.com",
	"doods.pro":     "doodstream.com",
	"dood.so":       "doodstream.com",
	"dood.to":       "doodstream.com",
	"doodapi.com":   "doodstream.com",
	"dood.watch":    "doodstream.com",
	"dood.cx":       "doodstream.com",
	"doodstream.co": "doodstream.com",
	"dood.la":       "doodstream.com",
	"dood.ws":       "doodstream.com",
	"dood.pm":       "doodstream.com",
	"dood.sh":       "doodstream.com",
	"dood.one":      "doodstream.com",
	"dood.tech":     "doodstream.com",
	"dood.wf":       "doodstream.com",
	"dood.yt":       "doodstream.com",
	"dooood.com":    "doodstream.com",
	"ds2play.com":   "doodstream.com",
	"ds2video.com":  "doodstream.com",
	"d0o0d.com":     "doodstream.com",
	"do0od.com":     "doodstream.com",
	"d0000d.com":    "doodstream.com",
	"d000d.com":     "doodstream.com",
	"dood.li":       "doodstream.com",
	"dood.work":     "doodstream.com",
	"dooodster.com": "doodstream.com",
	"vidply.com":    "doodstream.com",
	"do7go.com":     "doodstream.com",
	"all3do.com":    "doodstream.com",
	"doply.net":     "doodstream.com",
	"vide0.net":     "doodstream.com",
	"vvide0.com":    "doodstream.com",
	"d-s.io":        "doodstream.com",
	"dsvplay.com":   "doodstream.com",
	"myvidplay.com": "doodstream.com",
	"playmogo.com":  "doodstream.com",
	"my3cloud.com":  "doodstream.com",

	"pixeldra.in":     "pixeldrain.com",
	"pixeldrain.biz":  "pixeldrain.com",
	"pixeldrain.dev":  "pixeldrain.com",
	"pixeldrain.net":  "pixeldrain.com",
	"pixeldrain.nl":   "pixeldrain.com",
	"pixeldrain.tech": "pixeldrain.com",

	"gofile.net": "gofile.io",
	"upsto.re":   "upstore.net",
	"mfi.re":     "mediafire.com",
	"failiem.lv": "files.fm",

	"disk.yandex.ru":  "disk.yandex.net",
	"disk.yandex.com": "disk.yandex.net",
	"yadi.sk":         "disk.yandex.net",

	"pcloud.link": "pcloud.com",
	"pc.cd":       "pcloud.com",

	"4s.io":             "4shared.com",
	"4shared-china.com": "4shared.com",

	"docs.google.com":              "drive.google.com",
	"drive.usercontent.google.com": "drive.google.com",
	"1drv.ms":                      "onedrive.live.com",
	"we.tl":                        "wetransfer.com",
	"app.filemail.com":             "filemail.com",
	"send.cm":                      "send.now",
	"sendit.cloud":                 "send.now",
	"usersfiles.com":               "send.now",
	"tusfiles.com":                 "send.now",
	"tusfiles.net":                 "send.now",
	"userscloud.com":               "send.now",
	"usercdn.com":                  "send.now",

	"asdfiles.com":      "asdocs.net",
	"thotdrive.com":     "imgporn.to",
	"loadedfiles.org":   "loadedfiles.net",
	"loadedfiles.st":    "loadedfiles.net",
	"mediafile.cloud":   "mediafile.cc",
	"mediafiles.cc":     "mediafile.cc",
	"mediafiles.club":   "mediafile.cc",
	"usersdownload.com": "sbupload.com",
	"shareplace.com":    "shareplace.org",
	"ultimbox.com":      "ultimbox.org",
}

// Canonical returns the main domain of the hoster host belongs to, lower-cased
// and without a leading "www.". Other subdomains of an alias are left alone,
// as JDownloader's plugins do not accept them either. Any other host comes
// back normalised but otherwise unchanged.
func Canonical(host string) string {
	host = strings.TrimPrefix(strings.ToLower(strings.TrimSpace(host)), "www.")
	if main, ok := canonical[host]; ok {
		return main
	}
	return host
}

// aliases is canonical turned around: each main domain with its aliases.
var aliases = func() map[string][]string {
	m := map[string][]string{}
	for alias, main := range canonical {
		m[main] = append(m[main], alias)
	}
	for _, list := range m {
		slices.Sort(list)
	}
	return m
}()

// Names returns every domain of the hoster host belongs to, main domain first,
// normalised as Canonical does. A host the table does not know comes back
// alone.
func Names(host string) []string {
	main := Canonical(host)
	return append([]string{main}, aliases[main]...)
}

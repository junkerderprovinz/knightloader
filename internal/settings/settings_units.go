package settings

import (
	"encoding/json"
	"math"
	"strconv"

	"github.com/junkerderprovinz/knightloader/internal/rules"
)

// sizeUnit is the step every stored size and speed counts in.
const sizeUnit = 1024

// rescaleSizes converts a settings file written in steps of 1000 into steps of
// 1024 once, so each figure reads on the page as it was typed: a limit of
// 30 MB/s stored as 30 000 000 becomes 30 x 1024 x 1024. A file that carries
// sizeUnit was written in steps of 1024 already, and so was one that keeps the
// upload limit in uploadLimitKiBs only. It reports whether it changed anything,
// so the load writes the file back and never converts it twice.
//
// Each figure keeps the number its field showed, two decimals in the unit it
// was shown in, and multiplies it out in steps of 1024. A whole 30 MB/s stays
// exactly 30 MB/s, and a figure no round number was typed for, such as
// 10 485 760 shown as 10.49 MB/s, still reads 10.49 MB/s. The counts typed in
// MB, the log file's size and a live recording's limit, are stored as typed
// and need nothing.
func rescaleSizes(raw []byte, n Settings) (Settings, bool) {
	var doc struct {
		SizeUnit *int64 `json:"sizeUnit"`
		Torrent  struct {
			KiBs  *json.RawMessage `json:"uploadLimitKiBs"`
			Bytes *json.RawMessage `json:"uploadLimit"`
		} `json:"torrent"`
	}
	if json.Unmarshal(raw, &doc) != nil || doc.SizeUnit != nil {
		return n, false
	}
	n.SizeUnit = sizeUnit
	if doc.Torrent.KiBs != nil && doc.Torrent.Bytes == nil {
		return n, true
	}
	n.SpeedLimit = stepped(n.SpeedLimit)
	n.Torrent.UploadLimit = stepped(n.Torrent.UploadLimit)
	n.Torrent.MinFileSize = stepped(n.Torrent.MinFileSize)
	n.Quiet.SpeedLimit = stepped(n.Quiet.SpeedLimit)
	n.Quiet.UploadLimit = stepped(n.Quiet.UploadLimit)
	n.VolumeCapThrottle = stepped(n.VolumeCapThrottle)
	n.Schedule = append(n.Schedule[:0:0], n.Schedule...)
	for i := range n.Schedule {
		n.Schedule[i].Limit = stepped(n.Schedule[i].Limit)
	}
	n.Categories = append(n.Categories[:0:0], n.Categories...)
	for i, c := range n.Categories {
		n.Categories[i].SpeedLimit = stepped(c.SpeedLimit)
		if c.TorrentFiles != nil {
			own := *c.TorrentFiles
			own.MinFileSize = stepped(own.MinFileSize)
			n.Categories[i].TorrentFiles = &own
		}
	}
	n.VolumeCap = inGB(n.VolumeCap)
	n.DiskReserve = inGB(n.DiskReserve)
	n.DiskLowSpace = inGB(n.DiskLowSpace)
	n.DiskCriticalSpace = inGB(n.DiskCriticalSpace)
	n.Packagizer = rescaleRules(n.Packagizer)
	n.LinkFilter = rescaleRules(n.LinkFilter)
	return n, true
}

// stepped converts a figure a field showed in KB, MB or GB, the largest that
// made at least one, or in KB below that.
func stepped(n int64) int64 {
	k := 1
	for k < 3 && float64(n) >= math.Pow(1000, float64(k+1)) {
		k++
	}
	return shownIn(n, k)
}

// inGB converts a figure a field showed in GB whatever its size.
func inGB(n int64) int64 { return shownIn(n, 3) }

// shownIn is n as the number a field showed in the unit 1000^k, two decimals,
// multiplied out in 1024^k. A figure that showed as 0.00 is scaled by the
// ratio of the two units instead, so a few bytes do not turn into none.
func shownIn(n int64, k int) int64 {
	if n <= 0 {
		return n
	}
	shown := math.Round(float64(n)/math.Pow(1000, float64(k))*100) / 100
	if shown == 0 {
		return int64(math.Round(float64(n) * math.Pow(1.024, float64(k))))
	}
	return int64(math.Round(shown * math.Pow(1024, float64(k))))
}

// rescaleRules converts the sizes in the file size conditions. The rule editor
// showed them in KB, MB or GB from a kilobyte on and as bytes below one.
func rescaleRules(set rules.Set) rules.Set {
	set.Rules = append(set.Rules[:0:0], set.Rules...)
	for i, r := range set.Rules {
		conds := append(r.Conditions[:0:0], r.Conditions...)
		for j, c := range conds {
			if c.Field != rules.FieldFilesize {
				continue
			}
			c.Min, c.Max = ruleSize(c.Min), ruleSize(c.Max)
			if v, err := strconv.ParseInt(c.Value, 10, 64); err == nil {
				c.Value = strconv.FormatInt(ruleSize(v), 10)
			}
			conds[j] = c
		}
		set.Rules[i].Conditions = conds
	}
	return set
}

func ruleSize(n int64) int64 {
	if n < 1000 {
		return n
	}
	return stepped(n)
}

// Package kept holds on to the important files an AI's command deletes, for a
// week, so they can be put back. Before the command runs, every file worth
// keeping gets a second name (a hard link) in the store; no content is copied.
// When the command has ended, only what is really gone stays. Nothing leaves
// the computer.
package kept

import (
	"path/filepath"
	"strings"
)

// Rules is what the owner of the computer wants kept.
type Rules struct {
	Documents bool
	Media     bool
	Code      bool
	// Folders in which everything is kept, whatever its type.
	Folders []string
}

// Reason is why a file was not kept.
type Reason string

const (
	// Rebuildable files can be installed or built again.
	Rebuildable Reason = "rebuildable"
	// Temporary is a cache, a log or a temporary file.
	Temporary Reason = "temporary"
	Installer Reason = "installer"
	// TurnedOff is a kind of file the owner does not want kept.
	TurnedOff Reason = "turned_off"
	// Large is a file of no known type over largeUnknown.
	Large Reason = "large"
	// OnlineOnly files are not on this computer, so there is nothing to keep.
	OnlineOnly Reason = "online_only"
	// NoRoom is an important file that is more than the store may hold.
	NoRoom Reason = "no_room"
	// Refused is an important file the system gives no second name, such as one
	// on another disk or one that belongs to someone else.
	Refused Reason = "refused"
)

// largeUnknown is how big a file of no known type may be and still be kept.
// Taking a small file for unimportant costs far more than keeping one too many.
const largeUnknown = 20 << 20

// largeKeyFile tells a private key from a Keynote document: both end in .key.
const largeKeyFile = 64 << 10

type kind int

const (
	unknownKind kind = iota
	documentKind
	mediaKind
	codeKind
	temporaryKind
	installerKind
)

var kindOf = kinds(map[kind]string{
	documentKind: `doc docx docm dot dotx rtf odt pages xls xlsx xlsm xlsb csv tsv ods numbers ppt pptx pptm odp key
		pdf txt md markdown rst tex epub mobi one eml msg ics vcf srt vtt`,
	mediaKind: `jpg jpeg jpe png gif webp heic heif avif bmp tif tiff raw cr2 cr3 nef arw dng orf rw2 raf svg ico icns
		mp4 m4v mov avi mkv webm wmv flv mpg mpeg mts m2ts 3gp mp3 m4a wav aif aiff flac ogg opus wma aac mid midi
		psd psb ai indd eps fig sketch xd afdesign afphoto blend c4d obj fbx stl step stp dwg dxf skp
		prproj aep drp fcpbundle logicx band als flp`,
	codeKind: `js mjs cjs jsx ts mts cts tsx vue svelte astro html htm css scss sass less py pyi ipynb rb php go rs java kt kts
		scala groovy c h cc cpp cxx hpp hh m mm swift cs fs vb lua pl pm r jl dart ex exs erl hs clj ml sql graphql gql proto
		sh bash zsh fish ps1 psm1 bat cmd json jsonc json5 yaml yml toml ini cfg conf config env properties xml plist lock
		gradle cmake mk tf tfvars tfstate dockerfile sln csproj fsproj vbproj vcxproj patch diff
		db sqlite sqlite3 db3 mdb accdb realm pem crt cer p12 pfx jks keystore ppk gpg asc kdbx ovpn mobileprovision p8`,
	temporaryKind: "log tmp temp cache pyc pyo o class swp swo part crdownload download pid",
	installerKind: "dmg exe msi msix appx pkg iso img deb rpm appimage apk ipa",
})

// Files that say what they are by their whole name.
var kindOfName = map[string]kind{
	"dockerfile": codeKind, "makefile": codeKind, "gemfile": codeKind, "rakefile": codeKind, "procfile": codeKind,
	"license": documentKind, "readme": documentKind,
	"id_rsa": codeKind, "id_dsa": codeKind, "id_ecdsa": codeKind, "id_ed25519": codeKind,
	".ds_store": temporaryKind, "thumbs.db": temporaryKind, "desktop.ini": temporaryKind,
}

func kinds(lists map[kind]string) map[string]kind {
	out := map[string]kind{}
	for k, list := range lists {
		for _, ext := range strings.Fields(list) {
			out[ext] = k
		}
	}
	return out
}

func kindOfFile(name string) kind {
	name = strings.ToLower(name)
	if k, ok := kindOfName[name]; ok {
		return k
	}
	if name == ".env" || strings.HasPrefix(name, ".env.") {
		return codeKind
	}
	return kindOf[strings.TrimPrefix(filepath.Ext(name), ".")]
}

// place is what the folder a file lies in says about it.
type place struct {
	whole     bool // in one of Rules.Folders
	git       bool // in a .git folder: commits that were never pushed exist only here
	temporary bool // in the system's folder for caches or temporary files
}

// judge says whether a file is worth keeping, or why not.
func (r Rules) judge(name string, size int64, in place) (keep bool, why Reason) {
	k := kindOfFile(name)
	if in.git || size <= largeKeyFile && strings.EqualFold(filepath.Ext(name), ".key") {
		k = codeKind
	}
	switch {
	case in.whole:
		_, junk := kindOfName[strings.ToLower(name)]
		return !junk || k != temporaryKind, Temporary
	case in.temporary, k == temporaryKind:
		return false, Temporary
	case k == installerKind:
		return false, Installer
	case k == documentKind:
		return r.Documents, TurnedOff
	case k == mediaKind:
		return r.Media, TurnedOff
	case k == codeKind:
		return r.Code, TurnedOff
	}
	return size <= largeUnknown, Large
}

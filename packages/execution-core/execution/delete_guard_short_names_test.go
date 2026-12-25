package execution

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// namesOnDisk makes the guard see these folders, each under its short or its long
// name; real is where a path leads when that is not its long name.
func namesOnDisk(t *testing.T, long, real map[string]string) {
	t.Helper()
	oldReal, oldLong := realPath, longPath
	t.Cleanup(func() { realPath, longPath = oldReal, oldLong })
	longPath = func(path string) (string, bool) { p, ok := long[path]; return p, ok }
	realPath = func(path string) (string, error) {
		if p, ok := real[path]; ok {
			return p, nil
		}
		if p, ok := long[path]; ok {
			return p, nil
		}
		return "", errors.New("not there")
	}
}

func judged(t *testing.T, ctx DeleteGuardContext, command string, refused bool) {
	t.Helper()
	if reason := FindDangerousDelete(command, ctx); (reason != "") != refused {
		t.Errorf("%s: %q, want refused %v", command, reason, refused)
	}
}

// USERPROFILE and the like may hold a short name. What they protect is the
// folder, however a command names it.
func TestDeleteGuardProtectsAHomeGivenByItsShortName(t *testing.T) {
	namesOnDisk(t, map[string]string{
		`C:\Users\ANNSMI~1`:                       `C:\Users\Ann Smith`,
		`C:\Users\ANNSMI~1\Documents`:             `C:\Users\Ann Smith\Documents`,
		`C:\Users\ANNSMI~1\work`:                  `C:\Users\Ann Smith\work`,
		`C:\Users\ANNSMI~1\ONEDRI~1`:              `C:\Users\Ann Smith\OneDrive - Company`,
		`C:\Users\ANNSMI~1\work\node_modules\a~1`: `C:\Users\Ann Smith\work\node_modules\a~1`,
	}, nil)
	ctx := DeleteGuardContext{Platform: "win32", Cwd: `D:\work`, Home: `C:\Users\ANNSMI~1`,
		Env: map[string]string{"SystemDrive": "C:", "OneDriveCommercial": `C:\Users\ANNSMI~1\ONEDRI~1`}}
	for command, refused := range map[string]bool{
		`rd /s /q "C:\Users\Ann Smith"`:                       true,
		`rd /s /q "C:\Users\Ann Smith\Documents"`:             true,
		`rd /s /q C:\Users\ANNSMI~1\Documents`:                true,
		`rd /s /q "%USERPROFILE%\Documents"`:                  true,
		`rd /s /q "C:\Users\Ann Smith\.ssh\keys"`:             true,
		`rd /s /q "C:\Users\Ann Smith\OneDrive - Company"`:    true,
		`rd /s /q "C:\Users\Ann Smith\work\node_modules"`:     false,
		`rd /s /q "C:\Users\ANNSMI~1\work\node_modules\dist"`: false,
	} {
		judged(t, ctx, command, refused)
	}
}

// A junction: the folder's own name and the place it leads to are both the home.
func TestDeleteGuardProtectsAShortHomeThatIsALink(t *testing.T) {
	namesOnDisk(t, map[string]string{`C:\Users\ANNSMI~1`: `C:\Users\Ann Smith`}, map[string]string{`C:\Users\ANNSMI~1`: `D:\Homes\Ann`})
	ctx := DeleteGuardContext{Platform: "win32", Cwd: `D:\work`, Home: `C:\Users\ANNSMI~1`, Env: map[string]string{"SystemDrive": "C:"}}
	for _, command := range []string{`rd /s /q "C:\Users\Ann Smith\Documents"`, `rd /s /q D:\Homes\Ann\Documents`} {
		judged(t, ctx, command, true)
	}
}

func TestDeleteGuardKnowsAFolderReallyCalledSo(t *testing.T) {
	namesOnDisk(t, map[string]string{`D:\work\backup~2`: `D:\work\backup~2`, `D:\work`: `D:\work`}, nil)
	ctx := DeleteGuardContext{Platform: "win32", Cwd: `D:\work`, Home: `C:\Users\Ann`, Env: map[string]string{"SystemDrive": "C:"}}
	judged(t, ctx, `rd /s /q D:\work\backup~2`, false)
	judged(t, ctx, `rd /s /q D:\work\backup~2\old`, false)
	// Nothing on the disk has this name, so nobody can tell what it stands for.
	judged(t, ctx, `rd /s /q D:\work\BACKUP~3`, true)
	judged(t, ctx, `rd /s /q D:\work\backup~2\OLDFIL~1`, true)
}

// On a real Windows disk, whatever names it has: the temporary folder of a
// Windows account is often a short one.
func TestDeleteGuardOnARealWindowsDisk(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("short names are Windows'")
	}
	home := t.TempDir()
	long, err := filepath.EvalSymlinks(home)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Documents", "backup~2"} {
		if err := os.Mkdir(filepath.Join(home, name), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("home %s, on disk %s", home, long)
	ctx := LocalDeleteGuardContext(long)
	ctx.Home = home
	for _, folder := range []string{home, long} {
		judged(t, ctx, `rd /s /q "`+filepath.Join(folder, "Documents")+`"`, true)
		judged(t, ctx, `rd /s /q "`+filepath.Join(folder, "backup~2")+`"`, false)
	}
	if strings.Contains(home, "~") && len(longForms(home)) == 0 {
		t.Fatal("a short name was not written out")
	}
}

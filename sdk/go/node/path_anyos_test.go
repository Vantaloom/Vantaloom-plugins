package node

import "testing"

func TestPathAnyOSUnwrapsFileURIDevicePrefixesAndEnforcesLongestPrefixReadOnly(t *testing.T) {
	// 1. POSIX writable parent `/mnt` + deeper read-only sub-mount `/mnt/ro` with `file://` URIs.
	posixRW := []string{"/mnt"}
	posixRO := []string{"/mnt/ro"}
	for _, blocked := range []string{
		"/mnt/ro/secret.txt",
		"file:///mnt/ro/secret.txt",
		"file://localhost/mnt/ro/secret.txt",
		"file:///mnt/ro/sub%20dir/key.pem",
		JoinPathAnyOS("/mnt", "file:///mnt/ro/secret.txt"),
	} {
		if !IsBlockedByReadOnlyMountAnyOS(blocked, posixRW, posixRO) {
			t.Fatalf("SECURITY [R6 HIGH-2]: expected POSIX path %q to be blocked by /mnt/ro, got false", blocked)
		}
	}
	if IsBlockedByReadOnlyMountAnyOS("file:///mnt/rw-sub/ok.txt", posixRW, posixRO) {
		t.Fatal("expected /mnt/rw-sub/ok.txt under /mnt to remain writable")
	}

	// 2. Windows writable parent `D:\mnt` + deeper read-only sub-mount `D:\mnt\ro` with `\\?\`, `/D:/`, and `file:///D:/`.
	winRW := []string{`D:\mnt`}
	winRO := []string{`D:\mnt\ro`}
	for _, blocked := range []string{
		`D:\mnt\ro\secret.txt`,
		`\\?\D:\mnt\ro\secret.txt`,
		`/D:/mnt/ro/secret.txt`,
		`\D:\mnt\ro\secret.txt`,
		`file:///D:/mnt/ro/secret.txt`,
		`file://D:/mnt/ro/secret.txt`,
		JoinPathAnyOS(`D:\mnt`, `\\?\D:\mnt\ro\secret.txt`),
	} {
		if !IsAbsAnyOS(blocked) {
			t.Fatalf("expected IsAbsAnyOS(%q) == true", blocked)
		}
		if !IsBlockedByReadOnlyMountAnyOS(blocked, winRW, winRO) {
			t.Fatalf("SECURITY [R6 HIGH-2]: expected Windows path %q to be blocked by D:\\mnt\\ro, got false (clean=%q)", blocked, CleanPathAnyOS(blocked))
		}
	}

	// 3. UNC `file://server/share/...` and `\\?\UNC\server\share\...`.
	uncRW := []string{`\\fileserver\share`}
	uncRO := []string{`\\fileserver\share\ro`}
	for _, blocked := range []string{
		`file://fileserver/share/ro/secret.txt`,
		`\\?\UNC\fileserver\share\ro\secret.txt`,
	} {
		if !IsBlockedByReadOnlyMountAnyOS(blocked, uncRW, uncRO) {
			t.Fatalf("SECURITY [R6 HIGH-2]: expected UNC path %q to be blocked by \\\\fileserver\\share\\ro, got false (clean=%q)", blocked, CleanPathAnyOS(blocked))
		}
	}

	// 4. [R7 HIGH-1] Missing-slash Windows drive forms (`D:mnt/ro/...`, `/D:mnt/ro/...`, `file:///D:mnt/ro/...`, `D:ro/...`).
	for _, relDrive := range []string{
		`D:mnt/ro/secret.txt`,
		`/D:mnt/ro/secret.txt`,
		`file:///D:mnt/ro/secret.txt`,
		`D:ro/secret.txt`,
		`/D:ro/secret.txt`,
		`file:///D:ro/secret.txt`,
	} {
		if IsAbsAnyOS(relDrive) {
			t.Fatalf("[R7 HIGH-1] expected IsAbsAnyOS(%q) == false for missing-slash drive form", relDrive)
		}
		if !IsBlockedByReadOnlyMountAnyOS(relDrive, winRW, winRO) {
			t.Fatalf("SECURITY [R7 HIGH-1]: expected missing-slash Windows drive path %q to be blocked by D:\\mnt\\ro", relDrive)
		}
		joined := JoinPathAnyOS(`D:\mnt`, relDrive)
		if !IsBlockedByReadOnlyMountAnyOS(joined, winRW, winRO) {
			t.Fatalf("SECURITY [R7 HIGH-1]: JoinPathAnyOS(D:\\mnt, %q)=%q escaped D:\\mnt\\ro read-only check", relDrive, joined)
		}
	}

	// 5. [R8 HIGH-1] Multi-root Windows target where `primaryWritableRoot` (`D:\work`) is NOT `D:\mnt`:
	// `IsArgPathBlockedByReadOnlyMountAnyOS` MUST test raw un-joined `D:mnt/ro/...` BEFORE pre-joining onto `D:\work`!
	multiWinRW := []string{`D:\work`, `D:\mnt`}
	multiWinRO := []string{`D:\mnt\ro`}
	for _, blocked := range []string{
		`D:mnt/ro/secret.txt`,
		`/D:mnt/ro/secret.txt`,
		`file:///D:mnt/ro/secret.txt`,
		`D:ro/secret.txt`,
		`/D:ro/secret.txt`,
		`file:///D:ro/secret.txt`,
		`../mnt/ro/secret.txt`,
	} {
		if !IsArgPathBlockedByReadOnlyMountAnyOS(blocked, `D:\work`, multiWinRW, multiWinRO) {
			t.Fatalf("SECURITY BREACH [R8 HIGH-1]: multi-root Windows Stage-1 missed %q under primary=D:\\work roots=%v ro=%v", blocked, multiWinRW, multiWinRO)
		}
	}
	if IsArgPathBlockedByReadOnlyMountAnyOS(`ro/ok.txt`, `D:\work`, multiWinRW, multiWinRO) {
		t.Fatal("expected plain relative ro/ok.txt under primary D:\\work (D:\\work\\ro\\ok.txt) to remain writable")
	}

	// 6. [R9 HIGH-1] Single-leading-slash Windows paths (`/ro/...`, `\ro\...`, `file:///ro/...`, `/../mnt/ro/...`,
	// `file:///../mnt/ro/...`) and forward-slash UNC (`//fileserver/share/ro/...`), plus zero POSIX false positives!
	for _, singleSlash := range []string{
		`/ro/secret.txt`,
		`\ro\secret.txt`,
		`file:///ro/secret.txt`,
	} {
		if got := JoinPathAnyOS(`D:\mnt`, singleSlash); got != `D:\mnt\ro\secret.txt` {
			t.Fatalf("[R9 HIGH-1] JoinPathAnyOS(D:\\mnt, %q) = %q, want D:\\mnt\\ro\\secret.txt", singleSlash, got)
		}
		if !IsArgPathBlockedByReadOnlyMountAnyOS(singleSlash, `D:\mnt`, winRW, winRO) {
			t.Fatalf("SECURITY BREACH [R9 HIGH-1]: single-leading-slash Windows path %q bypassed D:\\mnt\\ro!", singleSlash)
		}
	}
	for _, multiSlash := range []string{
		`/../mnt/ro/secret.txt`,
		`\..\mnt\ro\secret.txt`,
		`file:///../mnt/ro/secret.txt`,
	} {
		if !IsArgPathBlockedByReadOnlyMountAnyOS(multiSlash, `D:\work`, multiWinRW, multiWinRO) {
			t.Fatalf("SECURITY BREACH [R9 HIGH-1]: single-leading-slash multi-root Windows path %q bypassed D:\\mnt\\ro!", multiSlash)
		}
	}
	if !IsBlockedByReadOnlyMountAnyOS(`//fileserver/share/ro/secret.txt`, uncRW, uncRO) {
		t.Fatal("SECURITY BREACH [R9 HIGH-1]: forward-slash UNC //fileserver/share/ro/secret.txt bypassed \\\\fileserver\\share\\ro!")
	}
	if IsArgPathBlockedByReadOnlyMountAnyOS(`/other/ok.txt`, `/work`, []string{`/work`}, []string{`/work/ro`}) {
		t.Fatal("POSIX /other/ok.txt must NOT be joined onto /work or falsely blocked by /work/ro")
	}

	// 7. [R10 HIGH-1] Windows UNC `JoinPathAnyOS` preservation, `\\server\share` `..` clamping, `/\` & `\/` mixed UNC,
	// and `\\.\UNC\` device prefix!
	if got := JoinPathAnyOS(`\\fileserver\share`, `ro/secret.txt`); got != `\\fileserver\share\ro\secret.txt` {
		t.Fatalf("[R10 HIGH-1] JoinPathAnyOS(UNC, rel) = %q, want \\\\fileserver\\share\\ro\\secret.txt", got)
	}
	if got := JoinPathAnyOS(`\\fileserver\share`, `/ro/secret.txt`); got != `\\fileserver\share\ro\secret.txt` {
		t.Fatalf("[R10 HIGH-1] JoinPathAnyOS(UNC, /rel) = %q, want \\\\fileserver\\share\\ro\\secret.txt", got)
	}
	if got := CleanPathAnyOS(`\\fileserver\share\..\..\ro\secret.txt`); got != `\\fileserver\share\ro\secret.txt` {
		t.Fatalf("[R10 HIGH-1] CleanPathAnyOS(UNC ..) = %q, want clamped \\\\fileserver\\share\\ro\\secret.txt", got)
	}
	for _, uncAttack := range []string{
		`ro/secret.txt`,
		`/ro/secret.txt`,
		`\ro\secret.txt`,
		`\\fileserver\share\..\..\ro\secret.txt`,
		`/\fileserver\share\ro\secret.txt`,
		`\/fileserver/share/ro/secret.txt`,
		`\\.\UNC\fileserver\share\ro\secret.txt`,
	} {
		if !IsArgPathBlockedByReadOnlyMountAnyOS(uncAttack, `\\fileserver\share`, uncRW, uncRO) {
			t.Fatalf("SECURITY BREACH [R10 HIGH-1]: UNC Stage-1 check missed %q (clean=%q)", uncAttack, CleanPathAnyOS(uncAttack))
		}
	}
}

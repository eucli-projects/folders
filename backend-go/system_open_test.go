package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestCollectionTargetOpenCommands(t *testing.T) {
	urlCommand, err := openCommandForCollectionTarget(collectionTarget{Kind: "url", URL: "https://example.com/docs"}, "windows")
	if err != nil {
		t.Fatal(err)
	}
	if urlCommand.Name != "rundll32" || len(urlCommand.Args) != 2 || urlCommand.Args[0] != "url.dll,FileProtocolHandler" || urlCommand.Args[1] != "https://example.com/docs" {
		t.Fatalf("unexpected windows url open command: %#v", urlCommand)
	}

	fileCommand, err := openCommandForCollectionTarget(collectionTarget{Kind: "file", Path: `E:\Docs\note.txt`}, "windows")
	if err != nil {
		t.Fatal(err)
	}
	if fileCommand.Name != "rundll32" || len(fileCommand.Args) != 2 || fileCommand.Args[0] != "url.dll,FileProtocolHandler" || fileCommand.Args[1] != `E:\Docs\note.txt` {
		t.Fatalf("unexpected windows file open command: %#v", fileCommand)
	}

	folderCommand, err := openCommandForCollectionTarget(folderTarget(`E:\Projects`), "windows")
	if err != nil {
		t.Fatal(err)
	}
	if folderCommand.Name != "explorer" || len(folderCommand.Args) != 1 || folderCommand.Args[0] != `E:\Projects` {
		t.Fatalf("unexpected windows folder open command: %#v", folderCommand)
	}
}

func TestOpenCommandForCollectionTargetResolvesIsolatedWorkDir(t *testing.T) {
	tempDir := t.TempDir()
	folderDir := filepath.Join(tempDir, "projects")
	fileDir := filepath.Join(tempDir, "docs")
	filePath := filepath.Join(fileDir, "note.txt")
	if err := os.MkdirAll(folderDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(fileDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filePath, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	fileCommand, err := openCommandForCollectionTarget(collectionTarget{Kind: "file", Path: filePath}, "windows")
	if err != nil {
		t.Fatal(err)
	}
	if fileCommand.Dir != fileDir {
		t.Fatalf("expected file command workdir %q, got %q", fileDir, fileCommand.Dir)
	}

	folderCommand, err := openCommandForCollectionTarget(folderTarget(folderDir), "windows")
	if err != nil {
		t.Fatal(err)
	}
	if folderCommand.Dir != folderDir {
		t.Fatalf("expected folder command workdir %q, got %q", folderDir, folderCommand.Dir)
	}

	wantHome := userHomeWorkDir()
	urlCommand, err := openCommandForCollectionTarget(collectionTarget{Kind: "url", URL: "https://example.com/docs"}, "windows")
	if err != nil {
		t.Fatal(err)
	}
	if urlCommand.Dir != wantHome {
		t.Fatalf("expected url command workdir %q, got %q", wantHome, urlCommand.Dir)
	}

	missingFile := filepath.Join(tempDir, "missing-dir", "ghost.txt")
	missingCommand, err := openCommandForCollectionTarget(collectionTarget{Kind: "file", Path: missingFile}, "windows")
	if err != nil {
		t.Fatal(err)
	}
	if missingCommand.Dir != wantHome {
		t.Fatalf("expected missing target workdir fallback %q, got %q", wantHome, missingCommand.Dir)
	}
}

func TestSanitizedExternalEnvStripsAppAndHostPrivateVars(t *testing.T) {
	input := []string{
		`PATH=C:\Windows\System32`,
		`USERPROFILE=C:\Users\demo`,
		`WEBVIEW2_USER_DATA_FOLDER=E:\poison\upper`,
		`webview2_user_data_folder=E:\poison\lower`,
		`WebView2_User_Data_Folder=E:\poison\mixed`,
		`WEBVIEW2_USER_DATA_FOLDER_EXTRA=keep-me`,
		`FW_APP_SESSION_TOKEN=top-secret-token`,
		`fw_app_data_dir=E:\folders\data`,
		`FW_APP_PORT=41001`,
		`FW_HOST_CONTROL_URL=http://127.0.0.1:41000`,
		`FOLDERS_INSTANCE=dev-01`,
		`folders_data_dir=E:\folders\custom`,
		`FOLDERS_BACKEND_PORT=20010`,
		`FOLDERS_CDP_PORT=20110`,
		`CUSTOM_USER_VAR=keep-custom`,
		`=C:=C:\work`,
	}

	got := sanitizedExternalEnv(input)
	want := []string{
		`PATH=C:\Windows\System32`,
		`USERPROFILE=C:\Users\demo`,
		`WEBVIEW2_USER_DATA_FOLDER_EXTRA=keep-me`,
		`CUSTOM_USER_VAR=keep-custom`,
		`=C:=C:\work`,
	}

	if !slices.Equal(got, want) {
		t.Fatalf("unexpected sanitized external env:\ngot:  %#v\nwant: %#v", got, want)
	}
}

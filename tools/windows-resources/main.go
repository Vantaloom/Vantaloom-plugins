// Command windows-resources embeds Windows branding before packaging and hashing.
// It runs on the build host for both amd64 and arm64 Go binaries.
package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/tc-hib/winres"
	"github.com/tc-hib/winres/version"
)

// Rasterized at 256px from docs/brand/vantaloom-app-icon.svg.
//
//go:embed icon.png
var iconPNG []byte

type executable struct {
	Path        string
	Description string
	Version     string
}

func stamp(icon *winres.Icon, exe executable) error {
	var info version.Info
	base, _, _ := strings.Cut(exe.Version, "-")
	parts := strings.Split(base, ".")
	if len(parts) != 3 || exe.Description == "" {
		return fmt.Errorf("invalid version or description for %s", exe.Path)
	}
	for i, part := range parts {
		value, err := strconv.ParseUint(part, 10, 16)
		if err != nil {
			return err
		}
		info.FileVersion[i] = uint16(value)
	}
	info.ProductVersion = info.FileVersion
	for key, value := range map[string]string{
		version.CompanyName:      "Vantaloom",
		version.ProductName:      "Vantaloom",
		version.FileDescription:  exe.Description,
		version.OriginalFilename: filepath.Base(exe.Path),
		version.FileVersion:      exe.Version,
		version.ProductVersion:   exe.Version,
	} {
		if err := info.Set(version.LangDefault, key, value); err != nil {
			return err
		}
	}
	input, err := os.ReadFile(exe.Path)
	if err != nil {
		return err
	}
	// A program may bring resources of its own: the desktop shell looks up its window icons by number.
	resources, err := winres.LoadFromEXE(bytes.NewReader(input))
	if errors.Is(err, winres.ErrNoResources) {
		resources, err = &winres.ResourceSet{}, nil
	}
	if err != nil {
		return err
	}
	resources.SetVersionInfo(info)
	if err := resources.SetIcon(winres.ID(1), icon); err != nil {
		return err
	}
	var output bytes.Buffer
	if err := resources.WriteToEXE(&output, bytes.NewReader(input)); err != nil {
		return err
	}
	return os.WriteFile(exe.Path, output.Bytes(), 0755)
}

func main() {
	var files []executable
	if err := json.NewDecoder(os.Stdin).Decode(&files); err != nil {
		log.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(iconPNG))
	if err != nil {
		log.Fatal(err)
	}
	icon, err := winres.NewIconFromResizedImage(img, []int{16, 20, 24, 32, 40, 48, 64, 128, 256})
	if err != nil {
		log.Fatal(err)
	}
	for _, exe := range files {
		if err := stamp(icon, exe); err != nil {
			log.Fatalf("%s: %v", exe.Path, err)
		}
	}
}

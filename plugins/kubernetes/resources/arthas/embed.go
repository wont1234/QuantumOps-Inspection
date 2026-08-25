package arthas

import (
	"archive/tar"
	"bytes"
	_ "embed"
	"io"
	"strings"
)

//go:embed arthas-bin.tar
var packageTar []byte

// PackageTar returns the bundled Arthas distribution tarball.
func PackageTar() []byte {
	return packageTar
}

// ExtractedFile represents a file extracted from the tar package
type ExtractedFile struct {
	Path  string
	Data  []byte
	Mode  int64
	IsDir bool
}

// GetExtractedFiles extracts all files from the bundled tar in memory
func GetExtractedFiles() ([]ExtractedFile, error) {
	reader := bytes.NewReader(packageTar)
	tarReader := tar.NewReader(reader)
	var files []ExtractedFile

	for {
		header, err := tarReader.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}

		cleanName := strings.TrimPrefix(header.Name, "./")
		if strings.HasPrefix(cleanName, "._") || strings.Contains(cleanName, "/._") {
			continue // skip AppleDouble metadata files
		}

		if header.Typeflag == tar.TypeDir {
			files = append(files, ExtractedFile{
				Path:  cleanName,
				IsDir: true,
				Mode:  header.Mode,
			})
			continue
		}

		if header.Typeflag == tar.TypeReg {
			data, err := io.ReadAll(tarReader)
			if err != nil {
				return nil, err
			}
			files = append(files, ExtractedFile{
				Path:  cleanName,
				Data:  data,
				IsDir: false,
				Mode:  header.Mode,
			})
		}
	}

	return files, nil
}


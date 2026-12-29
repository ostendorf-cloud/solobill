// SPDX-License-Identifier: Elastic-2.0

package httpserver

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"net/http"
)

const (
	// maxPictureBytes is the largest profile picture somebody can upload.
	maxPictureBytes = 5 << 20
	// accountExportRoute is the download of what the account shows about its person.
	accountExportRoute = "GET /v1/accounts/current/export"
)

// exportAccount sends the signed-in person a ZIP file with the own profile: the name in account.json
// and the picture as it is stored. A cleared name is null, a cleared picture is no file. It takes no
// id, so nobody can ask for another person.
func (s *server) exportAccount(w http.ResponseWriter, r *http.Request) {
	user := userFrom(r.Context())
	profile, err := s.Auth.Profile(r.Context(), user.ID)
	if err != nil {
		writeInternal(w, r, "reading the profile failed", err)
		return
	}
	account, err := json.MarshalIndent(struct {
		ID          string  `json:"id"`
		Email       string  `json:"email"`
		DisplayName *string `json:"display_name"`
	}{user.ID.String(), user.Email, profile.DisplayName}, "", "  ")
	if err != nil {
		writeInternal(w, r, "writing the profile failed", err)
		return
	}
	files := map[string][]byte{"account.json": append(account, '\n')}
	if len(profile.JPEG) > 0 {
		files["picture.jpg"] = profile.JPEG
	}
	var out bytes.Buffer
	archive := zip.NewWriter(&out)
	for _, name := range []string{"account.json", "picture.jpg"} {
		if files[name] == nil {
			continue
		}
		part, err := archive.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: s.Now().UTC()})
		if err == nil {
			_, err = part.Write(files[name])
		}
		if err != nil {
			writeInternal(w, r, "writing the profile failed", err)
			return
		}
	}
	if err := archive.Close(); err != nil {
		writeInternal(w, r, "writing the profile failed", err)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="solobill-account.zip"`)
	_, _ = w.Write(out.Bytes())
}

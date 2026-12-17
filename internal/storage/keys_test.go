package storage

import "testing"

func TestAudioKey(t *testing.T) {
	sha := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	if got := AudioKey(sha); got != "audio/"+sha+".mp3" {
		t.Fatalf("AudioKey = %q", got)
	}
	if !ValidSHA(sha) {
		t.Fatal("sha válido rechazado")
	}
	if ValidSHA("no-es-sha") || ValidSHA("ABCDEF") {
		t.Fatal("sha inválido aceptado")
	}
}

func TestArtKeys(t *testing.T) {
	sha := "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	if got := RawArtKey(sha, ".png"); got != "art/raw/"+sha+".png" {
		t.Fatalf("RawArtKey = %q", got)
	}
	if got := RawArtKey(sha, "../../evil"); got != "art/raw/"+sha+".jpg" {
		t.Fatalf("extensión no saneada: %q", got)
	}
	if got := ReleaseArtKey("abc-123", 300, ".jpg"); got != "art/abc-123/300.jpg" {
		t.Fatalf("ReleaseArtKey = %q", got)
	}
	if got := ReleaseArtKey("../../x", 999, ".jpg"); got != "art/x/600.jpg" {
		t.Fatalf("ruta no saneada: %q", got)
	}
	if got := ArtistArtKey("art-1", sha, 320); got != "art/artists/art-1/"+sha+"-320.jpg" {
		t.Fatalf("ArtistArtKey thumb = %q", got)
	}
	if got := ArtistArtKey("../../x", sha, 999); got != "art/artists/x/"+sha+"-320.jpg" {
		t.Fatalf("ArtistArtKey tamaño no saneado = %q", got)
	}
	if got := AvatarKey("user-1", "ABCDEF"); got != "avatars/user-1/abcdef.jpg" {
		t.Fatalf("AvatarKey = %q", got)
	}
	if got := AvatarKey("../../x", sha); got != "avatars/x/"+sha+".jpg" {
		t.Fatalf("AvatarKey ruta no saneada = %q", got)
	}
}

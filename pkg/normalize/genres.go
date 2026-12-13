package normalize

import "strings"

// genreTable sigue la lista oficial de ID3v1 extendida por Winamp (0–191).
// El índice corresponde al valor numérico del género.
//
// Nota: el valor 133 original de la lista es un término despectivo; se sustituye
// por una etiqueta neutra equivalente.
const genreTable = `Blues
Classic Rock
Country
Dance
Disco
Funk
Grunge
Hip-Hop
Jazz
Metal
New Age
Oldies
Other
Pop
R&B
Rap
Reggae
Rock
Techno
Industrial
Alternative
Ska
Death Metal
Pranks
Soundtrack
Euro-Techno
Ambient
Trip-Hop
Vocal
Jazz+Funk
Fusion
Trance
Classical
Instrumental
Acid
House
Game
Sound Clip
Gospel
Noise
Alternative Rock
Bass
Soul
Punk
Space
Meditative
Instrumental Pop
Instrumental Rock
Ethnic
Gothic
Darkwave
Techno-Industrial
Electronic
Pop-Folk
Eurodance
Dream
Southern Rock
Comedy
Cult
Gangsta
Top 40
Christian Rap
Pop/Funk
Jungle
Native American
Cabaret
New Wave
Psychedelic
Rave
Showtunes
Trailer
Lo-Fi
Tribal
Acid Punk
Acid Jazz
Polka
Retro
Musical
Rock & Roll
Hard Rock
Folk
Folk-Rock
National Folk
Swing
Fast Fusion
Bebop
Latin
Revival
Celtic
Bluegrass
Avantgarde
Gothic Rock
Progressive Rock
Psychedelic Rock
Symphonic Rock
Slow Rock
Big Band
Chorus
Easy Listening
Acoustic
Humour
Speech
Chanson
Opera
Chamber Music
Sonata
Symphony
Booty Bass
Primus
Porn Groove
Satire
Slow Jam
Club
Tango
Samba
Folklore
Ballad
Power Ballad
Rhythmic Soul
Freestyle
Duet
Punk Rock
Drum Solo
A Cappella
Euro-House
Dance Hall
Goa
Drum & Bass
Club-House
Hardcore
Terror
Indie
BritPop
Afro-Punk
Polsk Punk
Beat
Christian Gangsta Rap
Heavy Metal
Black Metal
Crossover
Contemporary Christian
Christian Rock
Merengue
Salsa
Thrash Metal
Anime
JPop
Synthpop
Abstract
Art Rock
Baroque
Bhangra
Big Beat
Breakbeat
Chillout
Downtempo
Dub
EBM
Eclectic
Electro
Electroclash
Emo
Experimental
Garage
Global
IDM
Illbient
Industro-Goth
Jam Band
Krautrock
Leftfield
Lounge
Math Rock
New Romantic
Nu-Breakz
Post-Punk
Post-Rock
Psytrance
Shoegaze
Space Rock
Trop Rock
World Music
Neoclassical
Audiobook
Audio Theatre
Neue Deutsche Welle
Podcast
Indie Rock
G-Funk
Dubstep
Garage Rock
Psybient`

var genreNames = func() []string {
	lines := strings.Split(genreTable, "\n")
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		out = append(out, strings.TrimSpace(l))
	}
	return out
}()

// GenreByID devuelve el nombre de un género ID3 numérico, o "" si no existe.
func GenreByID(id int) string {
	if id < 0 || id >= len(genreNames) {
		return ""
	}
	return genreNames[id]
}

// GenreCount expone cuántos géneros conoce la tabla (para tests).
func GenreCount() int { return len(genreNames) }

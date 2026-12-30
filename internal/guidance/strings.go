package guidance

import (
	"fmt"
	"math"
	"strings"
)

// SpokenDistance formats distance naturally for TTS in metric or imperial units.
func SpokenDistance(meters float64, units, lang string) string {
	if units == "imperial" {
		feet := meters * 3.28084
		if feet < 1000 {
			rounded := math.Round(feet/50.0) * 50
			if rounded < 50 {
				rounded = 50
			}
			if lang == "es" {
				return fmt.Sprintf("%.0f pies", rounded)
			}
			return fmt.Sprintf("%.0f feet", rounded)
		}
		miles := meters / 1609.344
		if lang == "es" {
			return fmt.Sprintf("%.1f millas", miles)
		}
		return fmt.Sprintf("%.1f miles", miles)
	}
	if meters < 950 {
		rounded := math.Round(meters/50.0) * 50
		if rounded < 50 {
			rounded = 50
		}
		if lang == "es" {
			return fmt.Sprintf("%.0f metros", rounded)
		}
		return fmt.Sprintf("%.0f meters", rounded)
	}
	km := meters / 1000.0
	if lang == "es" {
		return fmt.Sprintf("%.1f kilómetros", km)
	}
	return fmt.Sprintf("%.1f kilometers", km)
}

func LandmarkLabel(kind, lang string) string {
	if lang == "es" {
		switch kind {
		case "fuel":
			return "gasolinera"
		case "rest":
			return "área de descanso"
		case "service":
			return "taller"
		case "toll":
			return "peaje"
		case "border":
			return "frontera"
		case "garage":
			return "garaje"
		case "dealer":
			return "concesionario"
		case "port":
			return "puerto"
		case "railcrossing":
			return "cruce ferroviario"
		case "viewpoint":
			return "mirador"
		default:
			return ""
		}
	}
	switch kind {
	case "fuel":
		return "fuel station"
	case "rest":
		return "rest area"
	case "service":
		return "service station"
	case "toll":
		return "toll gate"
	case "border":
		return "border crossing"
	case "garage":
		return "garage"
	case "dealer":
		return "truck dealer"
	case "port":
		return "ferry port"
	case "railcrossing":
		return "railroad crossing"
	case "viewpoint":
		return "viewpoint"
	default:
		return ""
	}
}

func InstructionText(lang string, m Maneuver) string {
	if m.IsExit {
		if lang == "es" {
			if m.Turn == "left" {
				return "Toma la salida a la izquierda"
			}
			return "Toma la salida a la derecha"
		}
		if m.Turn == "left" {
			return "Take the exit to the left"
		}
		return "Take the exit to the right"
	}
	if lang == "es" {
		switch m.Severity + "-" + m.Turn {
		case "slight-left":
			return "Mantente a la izquierda"
		case "slight-right":
			return "Mantente a la derecha"
		case "sharp-left":
			return "Giro cerrado a la izquierda"
		case "sharp-right":
			return "Giro cerrado a la derecha"
		}
		if m.Turn == "left" {
			return "Gira a la izquierda"
		}
		return "Gira a la derecha"
	}
	switch m.Severity + "-" + m.Turn {
	case "slight-left":
		return "Keep left"
	case "slight-right":
		return "Keep right"
	case "sharp-left":
		return "Sharp left"
	case "sharp-right":
		return "Sharp right"
	}
	if m.Turn == "left" {
		return "Turn left"
	}
	return "Turn right"
}

func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToLower(s[:1]) + s[1:]
}

// TurnAnnouncement builds the spoken turn instruction, optionally referencing a nearby landmark.
func TurnAnnouncement(lang string, m Maneuver, distanceMeters float64, units string) string {
	inst := InstructionText(lang, m)
	landmarkSuffix := ""
	if m.LandmarkKind != "" {
		if lbl := LandmarkLabel(m.LandmarkKind, lang); lbl != "" {
			if lang == "es" {
				landmarkSuffix = " junto a la " + lbl
			} else {
				landmarkSuffix = " by the " + lbl
			}
		}
	}
	if distanceMeters <= 45 {
		if lang == "es" {
			return inst + " ahora"
		}
		return inst + " now"
	}
	distStr := SpokenDistance(distanceMeters, units, lang)
	if lang == "es" {
		return fmt.Sprintf("En %s, %s%s", distStr, lowerFirst(inst), landmarkSuffix)
	}
	return fmt.Sprintf("In %s, %s%s", distStr, lowerFirst(inst), landmarkSuffix)
}

// LandmarkAnnouncement builds a friendly spoken callout for an upcoming landmark ahead on route.
func LandmarkAnnouncement(lang string, lm UpcomingLandmark, units string) string {
	distStr := SpokenDistance(lm.DistanceMeters, units, lang)
	sidePhrase := ""
	if lang == "es" {
		if lm.Side == "right" {
			sidePhrase = " a la derecha"
		} else if lm.Side == "left" {
			sidePhrase = " a la izquierda"
		}
		switch lm.Kind {
		case "fuel":
			return fmt.Sprintf("Gasolinera a %s%s. Cambia de carril si necesitas combustible.", distStr, sidePhrase)
		case "toll":
			return fmt.Sprintf("Peaje a %s. Prepárate para reducir la velocidad.", distStr)
		case "border":
			return fmt.Sprintf("Cruce fronterizo a %s. Ten tus papeles listos.", distStr)
		case "railcrossing":
			return fmt.Sprintf("Cruce ferroviario a %s. Atento al tren.", distStr)
		case "rest":
			return fmt.Sprintf("Área de descanso a %s%s.", distStr, sidePhrase)
		case "service":
			return fmt.Sprintf("Taller de servicio a %s%s.", distStr, sidePhrase)
		default:
			return ""
		}
	}
	if lm.Side == "right" {
		sidePhrase = " on the right"
	} else if lm.Side == "left" {
		sidePhrase = " on the left"
	}
	switch lm.Kind {
	case "fuel":
		return fmt.Sprintf("Fuel station %s ahead%s. Change lane if you need fuel.", distStr, sidePhrase)
	case "toll":
		return fmt.Sprintf("Toll gate %s ahead. Prepare to slow down.", distStr)
	case "border":
		return fmt.Sprintf("Border crossing %s ahead. Have your papers ready.", distStr)
	case "railcrossing":
		return fmt.Sprintf("Railroad crossing %s ahead. Watch for trains.", distStr)
	case "rest":
		return fmt.Sprintf("Rest area %s ahead%s.", distStr, sidePhrase)
	case "service":
		return fmt.Sprintf("Service station %s ahead%s.", distStr, sidePhrase)
	default:
		return ""
	}
}

func OverspeedText(lang string, speedKmh, limitKmh float64, units string, severe bool) string {
	unitLabel := "km/h"
	spd, lim := math.Round(speedKmh), math.Round(limitKmh)
	if units == "imperial" {
		unitLabel = "mph"
		spd = math.Round(speedKmh * 0.621371)
		lim = math.Round(limitKmh * 0.621371)
	}
	if lang == "es" {
		if severe {
			return fmt.Sprintf("¡Cuidado! Vas demasiado rápido: %.0f en zona de %.0f %s.", spd, lim, unitLabel)
		}
		return fmt.Sprintf("Exceso de velocidad. Vas a %.0f en zona de %.0f %s.", spd, lim, unitLabel)
	}
	if severe {
		return fmt.Sprintf("Whoa, slow down! Doing %.0f in a %.0f %s zone.", spd, lim, unitLabel)
	}
	return fmt.Sprintf("Speeding. You are doing %.0f in a %.0f %s zone.", spd, lim, unitLabel)
}

func FatigueText(lang string, minutes int, urgent bool) string {
	if lang == "es" {
		if urgent {
			return fmt.Sprintf("Necesitas descansar pronto. Te quedan %d minutos antes de la pausa obligatoria.", minutes)
		}
		return fmt.Sprintf("Recordatorio de descanso: quedan unos %d minutos de conducción.", minutes)
	}
	if urgent {
		return fmt.Sprintf("You need to rest soon. Only %d minutes left before your mandatory break.", minutes)
	}
	return fmt.Sprintf("Heads up, driver: about %d minutes left before you should take a break.", minutes)
}

func ParkingBrakeText(lang string) string {
	if lang == "es" {
		return "El freno de mano sigue puesto."
	}
	return "Hey, your parking brake is still on."
}

func DamageText(lang string, cargoHit bool) string {
	if lang == "es" {
		if cargoHit {
			return "¡Ouch! La carga recibió un golpe. Conduce con cuidado."
		}
		return "Aviso: el camión ha sufrido daños."
	}
	if cargoHit {
		return "Ouch! Cargo took a hit. Easy on the bumps, driver."
	}
	return "Heads up, your truck just took some damage."
}

func JobStartText(lang, cargo, dest string, quips bool) string {
	if lang == "es" {
		if cargo != "" && dest != "" {
			if quips {
				return fmt.Sprintf("Nuevo viaje: %s hacia %s. ¡Buen camino!", cargo, dest)
			}
			return fmt.Sprintf("Nuevo viaje: %s hacia %s.", cargo, dest)
		}
		if dest != "" {
			return fmt.Sprintf("Ruta fijada hacia %s.", dest)
		}
		return "Nuevo trabajo iniciado."
	}
	if cargo != "" && dest != "" {
		if quips {
			return fmt.Sprintf("New job: %s heading to %s. Let's roll!", cargo, dest)
		}
		return fmt.Sprintf("New job: %s heading to %s.", cargo, dest)
	}
	if dest != "" {
		return fmt.Sprintf("Route set for %s.", dest)
	}
	return "New job started."
}

func ArrivalText(lang string, quips bool) string {
	if lang == "es" {
		if quips {
			return "Has llegado a tu destino. ¡Gran conducción!"
		}
		return "Has llegado a tu destino."
	}
	if quips {
		return "You have arrived at your destination. Nice driving, captain!"
	}
	return "You have arrived at your destination."
}

var enQuips = []string{
	"Smooth sailing so far! Keep it steady.",
	"Clean driving! Your cargo approves.",
	"Fifty kilometers of smooth trucking. Don't forget to stretch your shoulders.",
}

var esQuips = []string{
	"Todo sobre ruedas por ahora. Sigue así.",
	"¡Conducción impecable! Tu carga lo agradece.",
	"Otro buen tramo sin incidentes. Buen trabajo.",
}

func MilestoneQuip(lang string, index int) string {
	if lang == "es" {
		return esQuips[index%len(esQuips)]
	}
	return enQuips[index%len(enQuips)]
}

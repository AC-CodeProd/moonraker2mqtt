# Moonraker2MQTT

[![Go Version](https://img.shields.io/badge/Go-1.24.4-blue.svg)](https://golang.org/)
[![License: GPL-3.0](https://img.shields.io/badge/License-GPLv3-blue.svg)](https://www.gnu.org/licenses/gpl-3.0)

Un pont performant et robuste entre Moonraker (Klipper) et MQTT, écrit en Go. Ce projet permet l'intégration transparente de votre imprimante 3D avec des systèmes domotiques comme Home Assistant, Node-RED, ou tout autre système compatible MQTT.

[English](README.md)

## Cibles disponibles

- **Application hôte :** Linux, Windows et macOS ; comportement existant conservé.
- **Firmware expérimental :** ESP32-S3 avec TinyGo. Le portail de configuration a été testé sur le matériel indiqué ci-dessous.

Le portage ESP32-S3 est actuellement sur `feat/esp32s3-platform-structure`, sans fusion dans `main`. Sélectionner cette branche avant de suivre les commandes de compilation ci-dessous. Les instructions YAML, variables d’environnement, logs fichiers et systemd concernent uniquement l’application hôte. Voir [Firmware ESP32-S3](#firmware-esp32-s3-expérimental) pour la configuration embarquée et ses limites.

## 🚀 Fonctionnalités

- **Pont bidirectionnel** : Communication temps réel entre Moonraker et MQTT
- **Surveillance en temps réel** : État de l'imprimante, températures, progression d'impression
- **Contrôle à distance** : Envoi de commandes G-code et contrôle de l'imprimante via MQTT
- **Reconnexion automatique** : Gestion robuste des déconnexions réseau
- **Configuration flexible** : Support des variables d'environnement et fichiers YAML
- **Logs structurés** : Système de logging avancé avec différents niveaux
- **Support multi-plateforme** : Binaires disponibles pour Linux, Windows, et macOS (ARM64/AMD64)

## 📋 Table des matières

- [Installation](#-installation)
- [Configuration](#-configuration)
- [Utilisation](#-utilisation)
- [Commandes MQTT](#-commandes-mqtt)
- [Intégrations](#-intégrations)
- [Développement](#-développement)
- [Firmware ESP32-S3](#firmware-esp32-s3-expérimental)
- [Support](#-support)

## 🔧 Installation

### Binaire pré-compilé

1. Téléchargez le dernier binaire depuis les [releases GitHub](https://github.com/AC-CodeProd/moonraker2mqtt/releases)
2. Rendez-le exécutable :
```bash
chmod +x moonraker2mqtt-*-linux-amd64
sudo mv moonraker2mqtt-*-linux-amd64 /usr/local/bin/moonraker2mqtt
```

### Compilation depuis les sources

```bash
git clone https://github.com/AC-CodeProd/moonraker2mqtt.git
cd moonraker2mqtt
git switch feat/esp32s3-platform-structure
go mod download
go build -o moonraker2mqtt ./cmd/moonraker2mqtt
```

## ⚙️ Configuration

### Génération d'une configuration par défaut

```bash
moonraker2mqtt -generate-config
```

### Structure de configuration

```yaml
environment: development  # development | production | testing

moonraker:
  host: localhost                   # Adresse IP de Moonraker
  port: 7125                        # Port de Moonraker (défaut: 7125)
  api_key: ""                       # Clé API Moonraker (optionnel)
  ssl: false                        # Utiliser HTTPS/WSS
  timeout: 30                       # Timeout des requêtes (secondes)
  auto_reconnect: true              # Reconnexion automatique
  max_reconnect_attempts: 10        # Nombre max de tentatives
  call_interval: 2                  # Intervalle de surveillance (secondes)
  monitored_objects: |              # Objets Klipper à surveiller (JSON)
    {
      "print_stats": null,
      "toolhead": ["position"],
      "extruder": ["temperature", "target"],
      "heater_bed": ["temperature", "target"]
    }

mqtt:
  host: localhost                 # Broker MQTT
  port: 1883                      # Port MQTT (1883 non-TLS, 8883 TLS)
  username: ""                    # Nom d'utilisateur MQTT
  password: ""                    # Mot de passe MQTT  
  use_tls: false                  # Utiliser TLS/SSL
  client_id: moonraker2mqtt       # ID client MQTT
  topic_prefix: moonraker         # Préfixe des topics
  qos: 0                          # Qualité de service (0, 1, ou 2)
  retain: false                   # Messages persistants
  auto_reconnect: true            # Reconnexion automatique
  max_reconnect_attempts: 10      # Nombre max de tentatives
  commands_enabled: true          # Autoriser les commandes MQTT

logging:
  level: info                     # debug | info | warn | error
  format: text                    # text | json
```

### Variables d'environnement

Toutes les options de configuration peuvent être surchargées par des variables d'environnement :

```bash
export MOONRAKER_HOST=192.168.1.100
export MQTT_HOST=192.168.1.200
export MQTT_USERNAME=homeassistant
export MQTT_PASSWORD=secretpassword
export LOG_LEVEL=debug
```

## 🎯 Utilisation

### Démarrage basique

```bash
# Avec configuration par défaut
moonraker2mqtt

# Avec fichier de configuration personnalisé
moonraker2mqtt -config /path/to/config.yaml

# Afficher la version
moonraker2mqtt -version
```

### Structure des topics MQTT

Le bridge publie automatiquement sur ces topics :

```
moonraker/
├── state                    # État de connexion WebSocket
├── server/info             # Informations du serveur Moonraker
├── printer/info            # Informations de l'imprimante
├── klipper/state           # État de Klipper (ready, error, etc.)
├── objects/
│   ├── print_stats         # Statistiques d'impression
│   ├── toolhead           # Position de la tête d'impression
│   ├── extruder           # Températures extrudeur
│   └── heater_bed         # Températures lit chauffant
├── notifications/          # Notifications temps réel de Moonraker
│   ├── print_started
│   ├── print_paused
│   └── ...
└── commands               # Topic pour envoyer des commandes
```

### Exemples de données publiées

**État de l'imprimante** (`moonraker/klipper/state`) :
```
ready
```

**Statistiques d'impression** (`moonraker/objects/print_stats`) :
```json
{
  "filename": "test_print.gcode",
  "total_duration": 1234.56,
  "print_duration": 1200.00,
  "filament_used": 125.45,
  "state": "printing",
  "message": "",
  "info": {
    "total_layer": 100,
    "current_layer": 45
  }
}
```

**Températures** (`moonraker/objects/extruder`) :
```json
{
  "temperature": 210.2,
  "target": 210.0,
  "power": 0.8
}
```

## 🎮 Commandes MQTT

Les commandes MQTT utilisent des payloads JSON sur `<topic_prefix>/commands` et nécessitent `mqtt.commands_enabled: true`. Les exemples ci-dessous peuvent modifier l’état de l’imprimante ; ne les utiliser que si l’action est souhaitée.

### Exemples rapides

```bash
# Pause d'impression
mosquitto_pub -h localhost -t "moonraker/commands" \
  -m '{"command": "pause"}'

# Chauffage extrudeur
mosquitto_pub -h localhost -t "moonraker/commands" \
  -m '{"command": "set_temperature", "params": {"heater": "extruder", "target": 210}}'

# G-code personnalisé
mosquitto_pub -h localhost -t "moonraker/commands" \
  -m '{"command": "gcode", "params": {"script": "G28"}}'
```

## 🏠 Intégrations

### Home Assistant

```yaml
# configuration.yaml
mqtt:
  sensor:
    - name: "Printer State"
      state_topic: "moonraker/klipper/state"
      icon: mdi:printer-3d
    
    - name: "Print Progress"
      state_topic: "moonraker/objects/print_stats"
      value_template: "{{ (value_json.print_duration / value_json.total_duration * 100) | round(1) }}"
      unit_of_measurement: "%"
    
    - name: "Extruder Temperature"
      state_topic: "moonraker/objects/extruder"
      value_template: "{{ value_json.temperature }}"
      unit_of_measurement: "°C"

  button:
    - name: "Pause Print"
      command_topic: "moonraker/commands"
      payload_press: '{"command": "pause"}'
    
    - name: "Resume Print"
      command_topic: "moonraker/commands" 
      payload_press: '{"command": "resume"}'
```

### Node-RED

Exemple de flux Node-RED pour surveiller et contrôler l'imprimante :

```json
[
  {
    "id": "mqtt-in",
    "type": "mqtt in",
    "topic": "moonraker/objects/+",
    "qos": "0",
    "broker": "mqtt-broker"
  },
  {
    "id": "parse-json",
    "type": "json",
    "property": "payload"
  },
  {
    "id": "temperature-alert",
    "type": "switch",
    "property": "payload.temperature",
    "rules": [
      {"t": "gt", "v": "250"}
    ]
  }
]
```

## 🔄 Surveillance et maintenance

### Logs

Les logs sont écrits dans le dossier `logs/` :

```bash
# Suivre les logs en temps réel
tail -f logs/moonraker2mqtt.log

# Filtrer par niveau
grep "ERROR" logs/moonraker2mqtt.log
```

### Métriques de santé

Le bridge expose des métriques via les topics MQTT :

- `moonraker/state` : État de connexion WebSocket
- Logs structurés avec timestamps
- Reconnexions automatiques avec backoff exponentiel

### Service systemd

```ini
# /etc/systemd/system/moonraker2mqtt.service
[Unit]
Description=Moonraker to MQTT
After=network.target

[Service]
Type=simple
User=pi
Group=pi
WorkingDirectory=/opt/moonraker2mqtt
ExecStart=/usr/local/bin/moonraker2mqtt -config /opt/moonraker2mqtt/config.yaml
Restart=always
RestartSec=10

[Install]
WantedBy=multi-user.target
```

```bash
sudo systemctl enable moonraker2mqtt
sudo systemctl start moonraker2mqtt
sudo systemctl status moonraker2mqtt
```

## 🛠 Développement

### Prérequis

- Go 1.24.4+

### Configuration de l'environnement de développement

```bash
git clone https://github.com/AC-CodeProd/moonraker2mqtt.git
cd moonraker2mqtt
git switch feat/esp32s3-platform-structure

# Installation des dépendances
go mod download

# Lancement en mode développement avec Air (rechargement automatique)
go install github.com/air-verse/air@latest
air

# Tests
go test -v ./...

# Tests avec couverture
go test -v -race -coverprofile=coverage.out ./...
go tool cover -html=coverage.out
```

### Vérifications locales

Utiliser **golangci-lint v2.4.0** avec le fichier `.golangci.yml` du dépôt.
Vérifier séparément le profil hôte et les adaptateurs MCU exécutés sur l’hôte :

```sh
go test -count=1 ./...
go vet ./...
GOFLAGS=-buildvcs=false golangci-lint run ./...

go test -count=1 -tags=natiu,lowmem,native_storage_fixture ./...
go vet -tags=natiu,lowmem,native_storage_fixture ./...
GOFLAGS=-buildvcs=false golangci-lint run ./... --build-tags=natiu,lowmem,native_storage_fixture
```

Le workflow lint réutilisable contrôle les deux profils et conditionne
l’automatisation des PR et les compilations de release hôte. Les tags
d’adaptateurs sélectionnent des tests Go sur l’hôte, **pas une exécution ESP32-S3
ni une compilation TinyGo**. Exécuter `-race` sur un hôte compatible : un échec
de démarrage tel que `unsupported VMA range` ne valide pas le détecteur de
courses. Des résultats locaux ne prouvent pas l’état CI d’une révision non poussée.

### Structure du projet

```text
cmd/moonraker2mqtt/        # Application hôte (Linux, Windows, macOS)
cmd/moonraker2mqtt-esp32/  # Point d’entrée TinyGo ESP32-S3
bridge/                   # Logique commune : topics, surveillance et commandes
moonraker/                # Client JSON-RPC Moonraker partagé
websocket/                # Transport partagé et limites propres à chaque cible
mqtt/interface.go         # Contrat MQTT commun
mqtt/paho.go              # Adaptateur Paho pour l’hôte (!tinygo)
mqtt/natiu.go             # Adaptateur natiu pour le firmware et les tests locaux
config/                   # Configuration portable ; chargement YAML/env côté hôte
logger/                   # Interface et logs série ; logs fichiers côté hôte
platform/host/            # Assemblage de l’application hôte
platform/esp32s3/         # Configuration à la compilation et démarrage Wi-Fi
utils/                    # Utilitaires de l’application hôte
version/                  # Métadonnées de compilation communes
```

### Contributions

1. Fork le projet
2. Créez une branche feature (`git checkout -b feature/amazing-feature`)
3. Committez vos changements (`git commit -m 'Add amazing feature'`)
4. Poussez vers la branche (`git push origin feature/amazing-feature`)
5. Ouvrez une Pull Request

### Build multi-plateforme

```bash
# Build manuel pour différentes architectures
GOOS=linux GOARCH=amd64 go build -o moonraker2mqtt-linux-amd64 ./cmd/moonraker2mqtt
GOOS=linux GOARCH=arm64 go build -o moonraker2mqtt-linux-arm64 ./cmd/moonraker2mqtt
GOOS=windows GOARCH=amd64 go build -o moonraker2mqtt-windows-amd64.exe ./cmd/moonraker2mqtt
GOOS=darwin GOARCH=amd64 go build -o moonraker2mqtt-darwin-amd64 ./cmd/moonraker2mqtt
GOOS=darwin GOARCH=arm64 go build -o moonraker2mqtt-darwin-arm64 ./cmd/moonraker2mqtt
```


## Firmware ESP32-S3 (expérimental)

### Prérequis

- Waveshare ESP32-S3-Zero (ESP32-S3FH4R2) avec puce ESP32-S3 de révision **v0.2** et **flash SPI de 4 Mio**. Le stockage des réglages exige l’identifiant JEDEC `0x464016` (`esptool flash-id` : `Manufacturer: 46`, `Device: 4016`). Une carte dont la révision de puce ou l’identifiant flash diffère peut afficher le portail, mais ne peut pas enregistrer les réglages.
- Câble USB-C de données et réseau Wi-Fi 2,4 GHz de confiance.
- Moonraker et un broker MQTT privé accessibles depuis la carte ; utiliser leurs adresses réseau, pas `localhost`.
- Python 3 avec `esptool` v5 d’Espressif pour installer l’image. Go et Docker ne sont nécessaires que pour compiler depuis les sources.

### Installation depuis une release GitHub

Télécharger `firmware-<version>-esp32-s3.bin` et `checksums.txt` depuis la même
release GitHub. L’image ne contient aucun réglage utilisateur. Remplacer
`<version>` et le port série ci-dessous par la version téléchargée et le port de la carte.

```sh
firmware='firmware-<version>-esp32-s3.bin'
port='/dev/ttyACM0'
awk -v file="$firmware" '$2 == file { print; found++ } END { if (found != 1) exit 1 }' checksums.txt > firmware.sha256 &&
  sha256sum -c firmware.sha256 &&
  python3 -m esptool --chip esp32s3 --port "$port" --baud 115200 --no-stub \
    --before usb-reset --after no-reset write-flash --flash-mode keep \
    --flash-freq keep --flash-size keep --no-compress 0x0 "$firmware"
```

Sous macOS, remplacer `sha256sum -c firmware.sha256` par `shasum -a 256 -c firmware.sha256`.
Une fois l’écriture réussie, débrancher puis rebrancher la carte pour la démarrer.
Pour une mise à jour, sauvegarder d’abord les réglages et ne pas effacer toute
la flash : les secteurs de réglages sont en dehors de l’image du firmware.

### Compilation depuis les sources

L’application Linux/Windows/macOS garde sa configuration, ses flags, Paho,
les logs, topics et commandes existants. Le firmware S3 ajoute une page de
configuration hors ligne en français et un stockage à deux emplacements. Sur
la carte compatible, avec les deux secteurs de réglages effacés, l’image publique
a ouvert automatiquement le portail WPA2, attribué une adresse IP par DHCP et
affiché le formulaire. Aucun réglage n’a été soumis lors de ce test. La sauvegarde
et la persistance des réglages après redémarrage ont été vérifiées séparément,
en mode configuration forcée.

La compilation locale nécessite Go 1.24.4+, Make, Python 3 et Docker capable
d’exécuter l’image de compilation Linux/arm64 épinglée.

```sh
make test vet build
make test-firmware-adapter
make firmware
```

La compilation utilise **TinyGo 0.45.0 standard / Go 1.27.4 / LLVM 22.1.4**,
image ARM64 exacte
`tinygo/tinygo@sha256:b1f394f58a77f2877c6085f39daf3205b978977b1e1c33ee7fbb80bbcb080d62`.
Aucune bibliothèque Go/TinyGo, aucun runtime ni compilateur n'est remplacé.
Précharger cette image et le cache des modules épinglés (`go mod download`) :
la compilation firmware ne télécharge ni image ni dépendance. `go.mod` sélectionne
les modules officiels `github.com/soypat/lneto v0.3.2` et
`github.com/soypat/natiu-mqtt v0.7.0`, sans replace ni copie vendue. Le pilote
radio conserve `tinygo.org/x/espradio v0.0.0-20260930175736-9a37b24578da`.

`make firmware` monte sources et modules en lecture seule, coupe le réseau,
retire les capacités et utilise l'UID courant avec des caches neufs dans un
répertoire privé `FIRMWARE_OUTPUT` (`build/stock-tinygo-0.45.0` par défaut).
Choisir un nouveau répertoire à chaque compilation. Les sorties sont
**`firmware.elf` et `firmware-raw.bin`, pas une image prête à installer**.
Les conteneurs arrêtés sont supprimés automatiquement. La cible par défaut
`targets/esp32s3-settings.json` hérite de `esp32s3-supermini` et conserve le
linker applicatif, les secteurs réservés, la RTC NOLOAD et les vecteurs IRAM.
Ni PSRAM utilisable, second cœur ni LED ne sont supposés.

Le workflow de release compare les sections RAM et XIP ajoutées au fichier ELF,
configure l’en-tête pour une flash de 4 Mio et recalcule le condensat de la
partie RAM. Pour préparer une image locale, utiliser le même script :

```sh
build_dir='build/stock-tinygo-0.45.0'
python3 targets/format-esp32s3.py --raw "$build_dir/firmware-raw.bin" \
  --elf "$build_dir/firmware.elf" --output "$build_dir/firmware-esp32-s3.bin"
```

Ne jamais flasher `firmware-raw.bin`. Les outils de capture et de qualification
matérielle ne sont pas distribués dans ce dépôt.

### Première configuration

Sans paramètres enregistrés ni configuration `-X` valide, rejoindre
`Moonraker-Setup` avec le mot de passe WPA2 initial public `Bridge-3YMM6-J8AQV`,
puis ouvrir `http://192.168.4.1`. Aucun terminal série USB n’est nécessaire.
Rester connecté si le téléphone signale l’absence d’Internet. Si le navigateur
demande l’accès au réseau local, l’autoriser. Utiliser `http://`, pas `https://`.
Faites la première configuration dans un endroit de confiance : le mot de passe
initial est public et le portail utilise HTTP. Le formulaire exige un mot de
passe personnel pour le portail (12 à 63 caractères ASCII imprimables, différent
du mot de passe initial). Il est enregistré au redémarrage avec les réglages et
utilisé à la prochaine ouverture du portail. Pour le changer après la première
configuration, rouvrir d’abord le portail comme indiqué ci-dessous, puis saisir
un nouveau mot de passe dans le formulaire. Il n’est jamais affiché ni prérempli.
DHCP est actif ; pas de DNS captif automatique.
Le formulaire couvre Wi-Fi, hôte/port/clé API Moonraker, hôte/port/authentification
MQTT, identifiant client, préfixe des topics, polling et commandes optionnelles.
Les secrets passent dans un POST JSON borné, jamais dans une URL. Aucun serveur
d’administration sur le LAN ni restitution des secrets enregistrés.

**Sauvegarder = préparer en RAM RTC → redémarrer → écrire avant initialisation
radio**, jamais écrire la flash pendant le Wi-Fi. HTTP 202 signifie « préparé »,
pas « durable ». Le démarrage suivant affiche `SETTINGS: durable record loaded`
après vérification CRC et relecture. Les paramètres persistants remplacent les
anciens paramètres `-X` optionnels (`WiFiSSID`, `MoonrakerHost`, `MQTTHost`, etc.).
Une image privée peut remplacer le mot de passe initial via l’option de
compilation `SetupPassword`, tant qu’aucun mot de passe personnel n’est enregistré.
Le point d’accès n’est jamais ouvert.

#### Rouvrir le portail après la première configuration

**Une fois des réglages valides enregistrés, le binaire public ne permet pas de
rouvrir le portail à la demande.** Pour y revenir, compiler une image temporaire
avec `FIRMWARE_LDFLAGS='-X moonraker2mqtt/platform/esp32s3.ForceSetup=true'`, la
formater comme indiqué ci-dessus, puis la flasher sur la carte. Préserver les
deux secteurs de réglages (`0x1fe000`–`0x1fffff`) : ne pas effacer toute la flash.
Pour se connecter, utiliser le mot de passe personnel du portail s’il a été
enregistré.

`ForceSetup` s’applique à chaque démarrage, y compris après une sauvegarde.
Pour remettre le pont en service, reflasher le binaire public ou une image
compilée sans `ForceSetup=true`, toujours en préservant les secteurs de réglages.

Un stockage corrompu, une version inconnue ou des générations ambiguës bloquent
la sauvegarde normale (HTTP 409) et proposent une réparation distincte. Saisir
les paramètres de remplacement, cocher la confirmation d’effacement des deux
secteurs puis confirmer le dialogue du navigateur. Le POST `/repair`, authentifié
et borné, prépare une opération protégée par CRC ; seuls les deux secteurs
réservés sont effacés/réinitialisés au démarrage suivant. **Une version inconnue
n’est effacée qu’après cette confirmation.** Sauvegarder les preuves si nécessaire.
Les erreurs d’E/S ou de relecture n’autorisent pas la réparation : diagnostiquer
le stockage. HTTP 202 ne prouve pas la durabilité ; une réparation interrompue
peut perdre les deux anciens enregistrements. Aucun effacement ni nouvel essai
automatique.

### État de validation et limites

L'adaptation standard conserve les abonnements MQTT bornés, les payloads en
flux, les buffers de réception WebSocket empruntés, le décodage typé de l'état
Klippy avec repli en cas de collision, les workers réutilisables et la réservation
TCP native. Les connexions passent par l'adaptateur applicatif
`nativetcp` utilisant uniquement `Conn.Configure`, `StackAsync.DialTCP`
et `Conn.Abort` publics, sans extension privée du `net` TinyGo. Chaque protocole
conserve TX4096/RX1024/file4 et un Conn natif. Le retrait ferme les admissions,
joint la barrière de pompe réseau, interrompt puis draine les appels admis avant
réouverture ; les jetons de génération refusent flux et setters périmés. Les
enregistrements natifs invalidés restent bornés par les deux ports TCP puis sont
compactés lors d'un enregistrement public, sans API privée de détachement.
Le HTTP du portail conserve le `net` standard ; l'adresse locale configurée est
exposée par l'adaptateur.

La capacité des quatre handlers exacts est conservée. Un budget supplémentaire
de **16 demandes SUBSCRIBE par client MQTT natif** permet quatre tours complets
des quatre handlers. Succès, rejet et mauvais identifiant consomment un jeton.
Avant la demande 17, fermeture du transport et erreur récupérable : le chemin
normal de session, dans le même boot, joint les workers, crée un Client officiel
neuf, reconnecte, réabonne et synchronise les publications, même si le broker
était sain. Un SUBACK non sollicité, mal formé ou de mauvais ID termine la
génération avant décodage du paquet suivant ; l'ajout natif précédant la
validation applicative est inclus dans la borne. Ni réécriture des SUBACK ni
client MQTT alternatif. La grâce de session existante de 10 secondes ne change
pas. Cette borne précise d'historique/cycle de vie **ne garantit pas le pic
mémoire ni l'absence d'OOM**. Les événements TMW4/TMC3 utilisent l'horloge
applicative ; les anciens bindings natifs de diagnostic/ELF ne s'appliquent plus.

**La publication JSON possède maintenant toujours le résultat de `json.Marshal`
standard**, y compris sur MCU. La publication reste synchrone, mais réintroduit
la copie JSON finale et son allocation. Plus de bail privé d'encodeur ni de hooks
d'origine JSON/allocateur : ne pas attribuer à ce firmware les anciens gains
ou profils de producteurs. Le volume d'allocations et la pression de
fragmentation peuvent augmenter. Aucune nouvelle garantie de pic mémoire,
marge de pile ou stabilité MCU n'est apportée.

Un échec Wi-Fi au démarrage avec paramètres enregistrés demande toujours un
reboot contrôlé après le délai post-erreur existant de 30 secondes. L'appel
natif d'association lui-même n'est **ni annulable ni borné en durée**. La reprise
MQTT/Moonraker et le retrait natif restent distincts de ce reboot Wi-Fi : aucun
reboot MQTT de substitution ni worker de reprise abandonné. Comportement hôte
inchangé.

**Compiler sur MCU et qualifier physiquement sont deux étapes distinctes.**
L'observation historique d'une heure utilisait un compilateur modifié : elle
ne qualifie pas ce firmware standard. Les anciens chiffres flash/RAM statique
ne sont pas des mesures stock actuelles. Ni installation, trafic imprimante/broker,
écriture de paramètres ni essai physique ne sont autorisés ou impliqués par
les tests hôte ou une compilation réussie.

Deux secteurs de 4Kio sont réservés dans `[0x1fe000, 0x200000)`, volontairement
sous la géométrie ROM par défaut de 2Mio sur la vraie flash de 4Mio. Le linker
refuse le chevauchement de l’image ; aucun changement aveugle de géométrie.
La préparation RTC est `NOLOAD`, hors segments de l’image et effacement BSS.
C’est une preuve de placement statique, **pas encore un essai de rétention lors
d’un reset physique**. Avant tout accès, le driver vérifie puce/révision,
callbacks ROM, sécurité, cœur1 en reset et absence de mappings PSRAM. Tous les
accès flash sont définitivement bloqués pour ce démarrage avant la radio.
Wrapper et vecteurs d’exception temporaires utilisent uniquement IRAM/ROM.

Avant tout flashage, obtenir une autorisation explicite pour l'image et l'action
exactes. La qualification erase/program des paramètres exige aussi une
autorisation distincte ; ni effacement complet ni changement d'eFuse. L'ancien
avertissement SHA ROM indépendant n'est pas prétendu corrigé par cette adaptation.

MQTT TCP et `ws://` sans TLS ; QoS0 ; 4 abonnements exacts, payload MQTT 4096
octets, topics 256 octets, 4 commandes en file, 4 messages WebSocket en file,
8 requêtes JSON-RPC simultanées et trames WebSocket de 16Kio. Pas d’OTA, de
DNS captif automatique ni de qualification watchdog. L’initialisation Wi-Fi
n’est tentée qu’une fois par démarrage. **Avec des paramètres persistants valides,
un échec initial suit le redémarrage contrôlé décrit plus haut**, et non un
retour au portail après six essais. Avec uniquement une configuration de repli
`-X` valide, les échecs association/DHCP peuvent être retentés avec une attente
de 5–30 secondes, puis portail de secours après six échecs ; une erreur
d’initialisation radio ou d’arrêt non sûr exige un reset. Aucun de ces chemins
n’efface les paramètres durables. Deux emplacements TCP simultanés sont réservés
à MQTT et Moonraker ; la pompe réseau est jointe avant remplacement d’une pile
ayant échoué avant le bridge. Une perte d’association annule la session puis
provoque un redémarrage logiciel, qui invalide le RTC en attente et préserve les
paramètres durables. Les interruptions ordinaires des services MQTT/Moonraker
utilisent leurs chemins de reprise réutilisables dans le même boot, pas cette
politique de reset Wi-Fi. Tests de régression, deux sockets lneto réels en mémoire
et compilation avec le pilote épinglé passent ; reprise sur carte, mémoire
dynamique et tests prolongés restent non qualifiés. Aucun broker ni imprimante
de production contacté. Secrets en clair dans les artefacts et la
flash : garder les binaires privés et utiliser un LAN de confiance. Les limites
Linux ne changent pas.

## 🐛 Dépannage

### Problèmes courants

**Connexion WebSocket échoue** :
```bash
# Vérifiez la connectivité
curl http://moonraker-ip:7125/server/info

# Vérifiez les logs
grep "WebSocket" logs/moonraker2mqtt.log
```

**Connexion MQTT échoue** :
```bash
# Test de connectivité MQTT
mosquitto_pub -h mqtt-broker -t test -m "hello"

# Vérifiez les credentials
grep "MQTT" logs/moonraker2mqtt.log
```

**Performance** :
```bash
# Réduisez l'intervalle de surveillance
# Dans config.yaml : call_interval: 5  # au lieu de 2

# Limitez les objets surveillés
# Modifiez monitored_objects pour inclure uniquement les objets nécessaires
```

### Debug avancé

```bash
# Mode debug
export LOG_LEVEL=debug
moonraker2mqtt

# Trace réseau
tcpdump -i any -w capture.pcap host moonraker-ip

# Métriques système
htop
iotop
```

## 📄 License

Ce projet est sous licence GPL-3.0. Voir le fichier [LICENSE.txt](LICENSE.txt) pour plus de détails.

## 🤝 Support

- 🐛 [Issues GitHub](https://github.com/AC-CodeProd/moonraker2mqtt/issues)

## 🎯 Roadmap

---

**Développé avec ❤️ par [AC-CodeProd](https://github.com/AC-CodeProd)**
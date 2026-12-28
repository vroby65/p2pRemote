# Dipendenze e provenienza

Il codice originale e il derivato sono distribuiti sotto la licenza AGPL-3.0 conservata in `LICENSE`. Autori e copyright originali rimangono nei rispettivi file. Consultare anche `THIRD_PARTY_LICENSES.md` per le dipendenze del prodotto originale.

Il prototipo Go usa Pion WebRTC v4 (MIT), Pion DataChannel (MIT) e Gorilla WebSocket (BSD-2-Clause); tutte le versioni esatte, comprese le dipendenze transitive, sono registrate in `host/go.mod` e `host/go.sum`. I file di licenza delle dipendenze rimangono nei moduli distribuiti dagli autori. Il prototipo usa la libreria standard Go `crypto/tls` e `crypto/x509`; il browser usa Web Crypto Ed25519 e l'host Go JOSE v4 (Apache-2.0) per JWS. La libreria c-shared integra gli interceptor Pion per RTCP/TWCC/GCC. Il viewer non aggiunge dipendenze JavaScript esterne.

Non sono incorporati sorgenti di MiroTalk: il client implementa il suo protocollo osservato. Nessun segreto di produzione è letto o distribuito. I pacchetti generati includono la licenza del progetto e gli avvisi applicabili delle dipendenze. Il sorgente corrispondente è collegato dalla UI. Le licenze Go complete sono raccolte in `host/THIRD_PARTY_LICENSES.txt` e distribuite come `GO_LICENSES.txt`.

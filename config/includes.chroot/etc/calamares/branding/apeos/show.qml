import QtQuick 2.0
import calamares.slideshow 1.0

Presentation {
    id: presentation

    Timer {
        interval: 8000
        running: true
        repeat: true
        onTriggered: presentation.goToNextSlide()
    }

    Slide {
        Rectangle {
            anchors.fill: parent
            color: "#131016"

            Image {
                anchors.fill: parent
                source: "welcome.png"
                fillMode: Image.PreserveAspectCrop
                opacity: 0.45
            }

            Column {
                anchors.centerIn: parent
                spacing: 14

                Image {
                    anchors.horizontalCenter: parent.horizontalCenter
                    source: "logo.png"
                    width: 120
                    height: 120
                    fillMode: Image.PreserveAspectFit
                }

                Text {
                    anchors.horizontalCenter: parent.horizontalCenter
                    text: "ApeOS 2.0 — Dusk Gibbon"
                    color: "#be7ef2"
                    font.pixelSize: 28
                    font.bold: true
                }

                Text {
                    anchors.horizontalCenter: parent.horizontalCenter
                    text: "Tiling i3 • Kitty & Yazi • CyberSec & Forensics"
                    color: "#f3ece7"
                    font.pixelSize: 16
                }
            }
        }
    }

    Slide {
        Rectangle {
            anchors.fill: parent
            color: "#131016"

            Image {
                anchors.fill: parent
                source: "welcome.png"
                fillMode: Image.PreserveAspectCrop
                opacity: 0.35
            }

            Column {
                anchors.centerIn: parent
                spacing: 12

                Text {
                    anchors.horizontalCenter: parent.horizontalCenter
                    text: "Prêt pour le quotidien & l'audit"
                    color: "#ff7a3d"
                    font.pixelSize: 26
                    font.bold: true
                }

                Text {
                    anchors.horizontalCenter: parent.horizontalCenter
                    text: "Nmap • Wireshark • Termshark • apeos todo • clin • kew • virt-manager"
                    color: "#f5a97f"
                    font.pixelSize: 15
                }
            }
        }
    }
}

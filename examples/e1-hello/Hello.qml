import QtQuick 2.2

// Minimal stock-menu demo app. Rendered by the pen's own qmlscene on the
// linuxfb backend. Tap anywhere to quit and fall back to the recorder UI.
Rectangle {
    width: 320
    height: 320
    color: "#1d2b53"

    Text {
        id: title
        anchors.centerIn: parent
        anchors.verticalCenterOffset: -28
        text: "Hello!"
        color: "white"
        font.pixelSize: 64
        font.bold: true
    }

    Text {
        anchors.top: title.bottom
        anchors.topMargin: 12
        anchors.horizontalCenter: parent.horizontalCenter
        text: "e1ctl demo app"
        color: "#9ad1d4"
        font.pixelSize: 20
    }

    Text {
        anchors.bottom: parent.bottom
        anchors.bottomMargin: 18
        anchors.horizontalCenter: parent.horizontalCenter
        text: Qt.formatDateTime(new Date(), "yyyy-MM-dd hh:mm:ss") +
              "  ·  tap to close"
        color: "#7a8db5"
        font.pixelSize: 14
    }

    MouseArea {
        anchors.fill: parent
        onClicked: Qt.quit()
    }
}

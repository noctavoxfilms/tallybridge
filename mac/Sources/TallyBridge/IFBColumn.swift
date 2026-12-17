// La ruta del IFB para Talent. En esta primera versión nativa solo se ve su lugar: el audio
// (Program-Minus, Cue del Director, duck y limitador) se hace con el SDK de LiveKit para Swift en el
// paso siguiente (inventario, parte C). Mientras tanto, el IFB sigue en la 1.5.15.

import SwiftUI

struct IFBColumn: View {
    var body: some View {
        VStack(alignment: .leading, spacing: 18) {
            HStack(spacing: 12) {
                Text("IFB TALENT").font(TB.title(26, .heavy)).tracking(1)
                Spacer()
                Text(t("ui.ifbOff")).font(.system(size: 14)).foregroundStyle(TB.txt2)
            }
            .frame(height: 30)
            Text(t("ui.ifbIntro")).font(.system(size: 15)).foregroundStyle(Color(hex: 0xDDDDDD))
                .fixedSize(horizontal: false, vertical: true)
            Text(t("ui.ifbComing")).font(.system(size: 14)).foregroundStyle(TB.txt2)
                .fixedSize(horizontal: false, vertical: true)
            Spacer()
        }
        .padding(.horizontal, 24)
        .padding(.vertical, 20)
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .topLeading)
        .background(TB.bg)
    }
}

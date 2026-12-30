# Arma los íconos de la app de Windows (correr con un Python que tenga Pillow; en la Mac, /usr/local/bin/python3):
#   TallyBridge.ico       el de la app (el mismo dibujo de la 1.5 y de la Mac: icon.png), de 16 a 256 px
#   bandeja-*.ico          el de la bandeja: un punto del color del estado, como el de la barra de menús de la Mac
#   Store/*.png            los de la Microsoft Store y el menú Inicio (Package.appxmanifest)
# Los .ico y los .png quedan en el repo: el CI no necesita Pillow.
import pathlib
from PIL import Image, ImageDraw

AQUI = pathlib.Path(__file__).resolve().parent
RAIZ = AQUI.parent.parent
SALIDA = AQUI.parent / "TallyBridge" / "Assets"
SALIDA.mkdir(parents=True, exist_ok=True)

base = Image.open(RAIZ / "icon.png").convert("RGBA")
base.save(SALIDA / "TallyBridge.ico", sizes=[(s, s) for s in (16, 20, 24, 32, 40, 48, 64, 128, 256)])

ESTADOS = {
    "libre": (0x9A, 0x9A, 0x9A),      # sin switcher
    "conectada": (0xFF, 0xFF, 0xFF),  # conectada, nada al aire (el verde es solo de la previa)
    "aire": (0xFF, 0x3B, 0x3B),       # alguna cámara al aire
    "falla": (0xFF, 0x8C, 0x00),      # se cortó la switcher
}

def punto(lado, color):
    # Dibujado a 8x y achicado: borde suave. Un aro oscuro fino para que se vea en barras claras y oscuras.
    k = 8
    img = Image.new("RGBA", (lado * k, lado * k), (0, 0, 0, 0))
    d = ImageDraw.Draw(img)
    m = lado * k * 0.14
    d.ellipse([m, m, lado * k - m, lado * k - m], fill=(13, 13, 13, 200))
    a = m + k * 0.9
    d.ellipse([a, a, lado * k - a, lado * k - a], fill=color + (255,))
    return img.resize((lado, lado), Image.LANCZOS)

for nombre, color in ESTADOS.items():
    lados = (16, 20, 24, 32, 40, 48)
    imgs = [punto(l, color) for l in lados]
    imgs[-1].save(SALIDA / f"bandeja-{nombre}.ico", sizes=[(l, l) for l in lados], append_images=imgs[:-1])

# Los del paquete de la Microsoft Store. «targetsize» es el que usan la barra de tareas y el menú Inicio; sin la variante
# «unplated» Windows le pone un cuadrado de color detrás. En los mosaicos el dibujo va centrado con aire alrededor.
TIENDA = SALIDA / "Store"
TIENDA.mkdir(exist_ok=True)

def lienzo(ancho, alto, dibujo):
    img = Image.new("RGBA", (ancho, alto), (0, 0, 0, 0))
    chico = base.resize((dibujo, dibujo), Image.LANCZOS)
    img.paste(chico, ((ancho - dibujo) // 2, (alto - dibujo) // 2))
    return img

for escala in (100, 125, 150, 200, 400):
    def px(n):
        return int(n * escala / 100 + 0.5)
    for nombre, ancho, alto, dibujo in (("Square44x44Logo", 44, 44, 44), ("Square150x150Logo", 150, 150, 100),
                                        ("Wide310x150Logo", 310, 150, 100), ("StoreLogo", 50, 50, 50)):
        lienzo(px(ancho), px(alto), px(dibujo)).save(TIENDA / f"{nombre}.scale-{escala}.png", optimize=True)
for lado in (16, 20, 24, 30, 32, 36, 40, 48, 60, 64, 72, 80, 96, 256):
    for variante in ("", "_altform-unplated", "_altform-lightunplated"):
        lienzo(lado, lado, lado).save(TIENDA / f"Square44x44Logo.targetsize-{lado}{variante}.png", optimize=True)
print("listo:", sorted(p.name for p in SALIDA.glob("*.ico")), len(list(TIENDA.glob("*.png"))), "png de la Store")

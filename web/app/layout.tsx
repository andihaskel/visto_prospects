import "./style.css";
export const metadata = {
  title: "Visto · Marcas por descubrir",
  description: "Campañas, marcas y mensajes comerciales de Visto",
};
export default function Layout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="es">
      <head>
        <link
          rel="stylesheet"
          href="https://fonts.googleapis.com/css2?family=Instrument+Serif&family=Inter:wght@400;500;600&display=swap"
        />
      </head>
      <body>{children}</body>
    </html>
  );
}

import "./style.css";
export const metadata = {
  title: "Visto · Prospección comercial",
  description: "Panel de campañas y revisión comercial de Visto",
};
export default function Layout({ children }: { children: React.ReactNode }) {
  return (
    <html lang="es">
      <body>{children}</body>
    </html>
  );
}

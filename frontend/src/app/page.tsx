import { LoginButton } from "./login-button";

export default function Home() {
  return (
    <main className="flex min-h-dvh items-center justify-center px-6 py-16">
      <section className="w-full max-w-lg space-y-4 text-center">
        <p className="text-sm font-medium text-neutral-500">AirDrop</p>
        <h1 className="text-3xl font-semibold tracking-tight text-neutral-950">
          Hello World
        </h1>
        <p className="text-base leading-7 text-neutral-600">Hoge</p>
        <LoginButton />
      </section>
    </main>
  );
}

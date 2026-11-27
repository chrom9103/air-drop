// しばらくしたら消える知らせ（トースト）。シートより手前、画面の下に出す。
// 出しておく時間は呼び出し側で持つ（useTimedMessage）。message が null なら出さない。
export function Toast({ message }: { message: string | null }) {
  if (!message) return null;
  return (
    <p
      role="status"
      className="fixed inset-x-4 bottom-[max(24px,env(safe-area-inset-bottom))] z-20 mx-auto m-0 w-fit max-w-sm rounded-xl border border-line bg-white px-4 py-3 text-sm font-bold text-ink shadow-float"
    >
      {message}
    </p>
  );
}

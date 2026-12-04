// Text shared by the playground and the MCP App views.
import { langCode } from './format'

/** Passages to read aloud when recording a reference (varied phonetics, ~10–15 s). */
export const READING_SCRIPTS: Record<string, string> = {
  en: 'The morning light spilled across the kitchen table, and for a moment everything felt possible. I poured a cup of coffee, opened the window, and listened to the city slowly waking up.',
  vi: 'Ánh nắng buổi sáng tràn qua khung cửa sổ, và trong một khoảnh khắc mọi thứ dường như đều có thể. Tôi pha một tách cà phê, mở cửa, rồi lắng nghe thành phố từ từ thức giấc.',
  es: 'La luz de la mañana se derramaba sobre la mesa de la cocina, y por un momento todo parecía posible. Me serví un café, abrí la ventana y escuché a la ciudad despertar.',
  zh: '清晨的阳光洒在厨房的餐桌上，那一刻，一切仿佛都有可能。我倒了一杯咖啡，打开窗户，听着城市慢慢醒来。',
  ja: '朝の光が台所のテーブルに差し込み、一瞬、何でもできるような気がした。コーヒーを注ぎ、窓を開けて、街がゆっくりと目覚める音に耳を澄ませた。',
}

/** Short lines for auditioning a voice, with a tag or two to show expressiveness. */
export const TRY_LINES: Record<string, string> = {
  en: "[warmly] Hi, I'm glad you're here. [short pause] Let me tell you a quick story — <emphasis>you'll like this one</emphasis>.",
  vi: '[ấm áp] Xin chào, rất vui được gặp bạn. [ngắn gọn] Để mình kể bạn nghe một câu chuyện nhỏ nhé — <emphasis>chắc chắn bạn sẽ thích</emphasis>.',
  es: '[con calidez] Hola, me alegra que estés aquí. [pausa corta] Déjame contarte una historia — <emphasis>te va a encantar</emphasis>.',
  zh: '[温柔地] 你好，很高兴见到你。[短暂停顿] 让我给你讲一个小故事——<emphasis>你一定会喜欢</emphasis>。',
  ja: '[優しく] こんにちは、来てくれてうれしいです。[少し間を置いて] ちょっとした話をさせてください——<emphasis>きっと気に入りますよ</emphasis>。',
}

export function readingScript(lang: string): string {
  return READING_SCRIPTS[langCode(lang)] ?? READING_SCRIPTS.en
}

export function tryLine(lang: string): string {
  return TRY_LINES[langCode(lang)] ?? TRY_LINES.en
}

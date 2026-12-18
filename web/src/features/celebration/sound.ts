// WHAT: Plays a short celebratory victory fanfare through the browser Web Audio API.
// HOW: Sound is decorative and wrapped in a silent catch so failures never break the celebration.
let audioContext: AudioContext | null = null;

const FANFARE_NOTES: Array<{ frequency: number; start: number; duration: number }> = [
  { frequency: 523.25, start: 0.0, duration: 0.13 },
  { frequency: 523.25, start: 0.14, duration: 0.13 },
  { frequency: 523.25, start: 0.28, duration: 0.13 },
  { frequency: 659.25, start: 0.42, duration: 0.13 },
  { frequency: 783.99, start: 0.56, duration: 0.13 },
  { frequency: 1046.5, start: 0.7, duration: 0.75 },
];

export function playVictoryFanfare(): void {
  try {
    if (!audioContext) audioContext = new AudioContext();
    if (audioContext.state === "suspended") void audioContext.resume();
    const now = audioContext.currentTime;
    for (const note of FANFARE_NOTES) {
      const oscillator = audioContext.createOscillator();
      oscillator.type = "sawtooth";
      oscillator.frequency.value = note.frequency;
      const filter = audioContext.createBiquadFilter();
      filter.type = "lowpass";
      filter.frequency.value = 2800;
      const gain = audioContext.createGain();
      const t0 = now + note.start;
      const t1 = t0 + note.duration;
      gain.gain.setValueAtTime(0.0001, t0);
      gain.gain.exponentialRampToValueAtTime(0.22, t0 + 0.015);
      gain.gain.exponentialRampToValueAtTime(0.0001, t1);
      oscillator.connect(filter);
      filter.connect(gain);
      gain.connect(audioContext.destination);
      oscillator.start(t0);
      oscillator.stop(t1 + 0.02);
    }
  } catch {
    // Sound is decorative; never fail the celebration.
  }
}

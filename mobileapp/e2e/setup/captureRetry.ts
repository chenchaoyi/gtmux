// Retry only the screenshot. Replaying a tap can navigate to a different screen.
export function captureWithRetry(capture: () => void): void {
  try {
    capture();
  } catch (error) {
    if ((error as NodeJS.ErrnoException)?.code !== 'ETIMEDOUT') throw error;
    console.warn('Simulator screenshot timed out. Retrying once.');
    capture();
  }
}

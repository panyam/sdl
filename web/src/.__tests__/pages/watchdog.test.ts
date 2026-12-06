import { Watchdog } from '../../pages/WorkspaceViewerPage/watchdog';

/** A ping the test answers by hand: each call returns a promise and keeps its resolver. */
function manualPing() {
  const replies: Array<() => void> = [];
  const ping = vi.fn(() => new Promise<void>((resolve) => { replies.push(resolve); }));
  return { ping, replies };
}

describe('Watchdog', () => {
  beforeEach(() => { vi.useFakeTimers(); });
  afterEach(() => { vi.useRealTimers(); });

  it('stays healthy while pings answer', async () => {
    const changes: boolean[] = [];
    const dog = new Watchdog(() => Promise.resolve(), (s) => changes.push(s));
    dog.start();
    await vi.advanceTimersByTimeAsync(10_000);
    expect(dog.stalled).toBe(false);
    expect(changes).toEqual([]);
    dog.stop();
  });

  it('reports a stall 3s after a ping goes unanswered, and not before', async () => {
    const { ping } = manualPing();
    const changes: boolean[] = [];
    const dog = new Watchdog(ping, (s) => changes.push(s));
    dog.start();
    await vi.advanceTimersByTimeAsync(1000);
    expect(ping).toHaveBeenCalledTimes(1);
    await vi.advanceTimersByTimeAsync(2999);
    expect(changes).toEqual([]);
    await vi.advanceTimersByTimeAsync(1);
    expect(dog.stalled).toBe(true);
    expect(changes).toEqual([true]);
    await vi.advanceTimersByTimeAsync(5000);
    expect(ping).toHaveBeenCalledTimes(1);
    dog.stop();
  });

  it('clears the stall when the late reply arrives', async () => {
    const { ping, replies } = manualPing();
    const changes: boolean[] = [];
    const dog = new Watchdog(ping, (s) => changes.push(s));
    dog.start();
    await vi.advanceTimersByTimeAsync(5000);
    expect(changes).toEqual([true]);
    replies[0]();
    await vi.advanceTimersByTimeAsync(0);
    expect(dog.stalled).toBe(false);
    expect(changes).toEqual([true, false]);
    dog.stop();
  });

  it('counts a failed ping as an answer', async () => {
    const changes: boolean[] = [];
    const dog = new Watchdog(() => Promise.reject(new Error('boom')), (s) => changes.push(s));
    dog.start();
    await vi.advanceTimersByTimeAsync(10_000);
    expect(changes).toEqual([]);
    dog.stop();
  });

  it('stop clears a stall and ignores replies to earlier pings', async () => {
    const { ping, replies } = manualPing();
    const changes: boolean[] = [];
    const dog = new Watchdog(ping, (s) => changes.push(s));
    dog.start();
    await vi.advanceTimersByTimeAsync(5000);
    dog.stop();
    expect(dog.stalled).toBe(false);
    expect(changes).toEqual([true, false]);

    dog.start();
    await vi.advanceTimersByTimeAsync(1000);
    expect(ping).toHaveBeenCalledTimes(2);
    replies[0]();
    await vi.advanceTimersByTimeAsync(2999);
    expect(changes).toEqual([true, false]);
    await vi.advanceTimersByTimeAsync(1);
    expect(changes).toEqual([true, false, true]);
    dog.stop();
  });

  it('start is idempotent', async () => {
    const ping = vi.fn(() => Promise.resolve());
    const dog = new Watchdog(ping, () => {});
    dog.start();
    dog.start();
    await vi.advanceTimersByTimeAsync(3000);
    expect(ping).toHaveBeenCalledTimes(3);
    dog.stop();
  });
});

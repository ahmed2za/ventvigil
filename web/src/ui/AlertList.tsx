import { age } from "../domain/format";
import { alertMessage } from "../domain/status";
import type { Alert, Device, Room } from "../domain/types";
import { StateSymbol } from "./Symbol";

interface Props {
  alerts: Alert[];
  devices: Record<string, Device>;
  rooms: Room[];
  now: number;
  onSelect: (room: string) => void;
}

export function AlertList({ alerts, devices, rooms, now, onSelect }: Props) {
  if (alerts.length === 0)
    return <p className="meta">Nothing needs attention. Every room is within its limits.</p>;
  const roomOf = (device: string) => {
    const id = devices[device]?.room;
    return { id, name: rooms.find((r) => r.id === id)?.name ?? "an unassigned room" };
  };
  const sorted = [...alerts].sort((a, b) => Date.parse(b.opened_at) - Date.parse(a.opened_at));
  return (
    <ul className="alerts">
      {sorted.map((a) => {
        const room = roomOf(a.device);
        const level = a.metric === "offline" ? "offline" : "poor";
        return (
          <li key={a.id}>
            <button
              type="button"
              className={`alert lvl-${level}`}
              onClick={() => {
                if (room.id) onSelect(room.id);
              }}
            >
              <StateSymbol level={level} />
              <span>{alertMessage(a, room.name)}</span>
              <span className="when">Since {age(a.opened_at, now)}</span>
            </button>
          </li>
        );
      })}
    </ul>
  );
}

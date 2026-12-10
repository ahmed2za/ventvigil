import { age, formatNumber } from "../domain/format";
import { levelText, type RoomStatus } from "../domain/status";
import type { Room } from "../domain/types";
import { StateSymbol } from "./Symbol";

interface Props {
  rooms: Room[];
  statuses: Map<string, RoomStatus>;
  now: number;
  onSelect: (room: string) => void;
}

/** The same data as the plan, as a table: for screen readers and quick scanning. */
export function RoomList({ rooms, statuses, now, onSelect }: Props) {
  return (
    <table className="table">
      <caption className="sr-only">Air quality by room</caption>
      <thead>
        <tr>
          <th scope="col">Room</th>
          <th scope="col">State</th>
          <th scope="col" className="num">
            CO₂ ppm
          </th>
          <th scope="col" className="num">
            PM2.5 µg/m³
          </th>
          <th scope="col" className="num wide">
            °C
          </th>
          <th scope="col" className="num wide">
            RH %
          </th>
          <th scope="col" className="wide">
            Updated
          </th>
        </tr>
      </thead>
      <tbody>
        {rooms.map((r) => {
          const s = statuses.get(r.id);
          const level = s?.level ?? "empty";
          const latest = s?.devices.find((d) => d.latest)?.latest;
          return (
            <tr key={r.id}>
              <th scope="row">
                <button
                  type="button"
                  className="linklike"
                  onClick={() => {
                    onSelect(r.id);
                  }}
                >
                  {r.name}
                </button>
              </th>
              <td className={`lvl-${level}`}>
                <span className="state">
                  <StateSymbol level={level} />
                  {levelText(level)}
                </span>
              </td>
              {(["co2", "pm25", "temperature", "humidity"] as const).map((m) => (
                <td key={m} className={m === "co2" || m === "pm25" ? "num" : "num wide"}>
                  {latest ? formatNumber(m, latest.values[m].value) : "–"}
                </td>
              ))}
              <td className="wide">{latest ? age(latest.measured_at, now) : "never"}</td>
            </tr>
          );
        })}
      </tbody>
    </table>
  );
}

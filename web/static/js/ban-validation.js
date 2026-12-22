// Validate manual bans before submission; the backend remains authoritative.
(() => {
  const multicastStart = 224;
  const multicastEnd = 239;
  const maxOctet = 0xff;
  const nsPerSecond = 1_000_000_000n;
  const units = {
    ns: 1n,
    us: 1000n,
    µs: 1000n,
    μs: 1000n,
    ms: 1000000n,
    s: nsPerSecond,
    m: 60n * nsPerSecond,
    h: 3600n * nsPerSecond,
  };
  const minDuration = units.s;
  const maxDuration = 30n * 24n * units.h;

  const ip = document.getElementById("ban-ip");
  const duration = document.getElementById("ban-duration");
  if (!ip || !duration) return;

  // Reject the unspecified address and multicast range, matching Warden's unicast policy.
  const unicastIPv4 = (parts) =>
    parts.some((part) => part !== 0) &&
    !(parts[0] >= multicastStart && parts[0] <= multicastEnd);

  // Expand browser-normalized IPv6 and apply the same policy to mapped IPv4.
  const unicastIPv6 = (host) => {
    const halves = host.slice(1, -1).split("::");
    const left = halves[0] ? halves[0].split(":") : [];
    const right = halves[1] ? halves[1].split(":") : [];
    const words = [
      ...left,
      ...Array(8 - left.length - right.length).fill("0"),
      ...right,
    ].map((word) => parseInt(word, 16));
    if (words.slice(0, 5).every((word) => word === 0) && words[5] === 0xffff) {
      return unicastIPv4([
        words[6] >> 8,
        words[6] & maxOctet,
        words[7] >> 8,
        words[7] & maxOctet,
      ]);
    }
    return words.some((word) => word !== 0) && words[0] >> 8 !== 0xff;
  };

  // Accept strict IPv4 or bracket-free IPv6 addresses, without ports, CIDRs, or zones.
  const validIP = (value) => {
    if (!value.includes(":")) {
      const parts = value.split(".");
      return (
        parts.length === 4 &&
        unicastIPv4(parts.map(Number)) &&
        parts.every(
          (part) => /^(0|[1-9]\d{0,2})$/.test(part) && Number(part) <= maxOctet,
        )
      );
    }
    if (!/^[\da-fA-F:.]+$/.test(value)) return false;
    try {
      return unicastIPv6(new URL(`http://[${value}]/`).hostname);
    } catch {
      return false;
    }
  };

  // Sum fractional and compound Go durations in nanoseconds to avoid rounding.
  const validDuration = (value) => {
    if (value.startsWith("+")) value = value.slice(1);
    const token = /(\d+(?:\.\d*)?|\.\d+)(ns|us|µs|μs|ms|s|m|h)/gy;
    let offset = 0;
    let total = 0n;
    while (offset < value.length) {
      token.lastIndex = offset;
      const match = token.exec(value);
      if (!match) return false;
      const [whole, fraction = ""] = match[1].split(".");
      const scale = 10n ** BigInt(fraction.length);
      total += (BigInt((whole || "0") + fraction) * units[match[2]]) / scale;
      if (total > maxDuration) return false;
      offset = token.lastIndex;
    }
    return total >= minDuration;
  };

  // Bind native constraint validation to accessible messages and visual feedback.
  const bind = (field, validate, message) => {
    const hint = document.getElementById(
      field.getAttribute("aria-describedby"),
    );
    let touched = false;
    let animation;

    // Refresh validity on edits while delaying visible feedback until interaction.
    const update = () => {
      const value = field.value.trim();
      const valid = value.length <= field.maxLength && validate(value);
      field.setCustomValidity(valid ? "" : message);
      if (touched) {
        field.setAttribute("aria-invalid", String(!valid));
        hint.textContent = valid ? "" : message;
        hint.hidden = valid;
      }
      return valid;
    };

    // Highlight a rejected field without animation when reduced motion is requested.
    const reject = () => {
      touched = true;
      animation?.cancel();
      if (
        update() ||
        window.matchMedia("(prefers-reduced-motion: reduce)").matches
      )
        return;
      animation = field.animate(
        [
          { transform: "translateX(0)" },
          { transform: "translateX(-5px)" },
          { transform: "translateX(5px)" },
          { transform: "translateX(-3px)" },
          { transform: "translateX(0)" },
        ],
        { duration: 240, easing: "ease-out" },
      );
      animation.id = "validation-shake";
    };

    field.addEventListener("input", update);
    field.addEventListener("blur", reject);
    field.addEventListener("invalid", reject);
    window.addEventListener("pageshow", update);
    update();
  };

  bind(
    ip,
    validIP,
    "Enter a unicast IPv4 or IPv6 address, without a port or subnet prefix.",
  );
  bind(
    duration,
    validDuration,
    "Enter a duration from 1s to 720h (30 days), such as 30m or 1h30m. Days (d) are not supported.",
  );
})();

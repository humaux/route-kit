"use strict";

// Embedded in the override. QuickJS has no zlib or browser decompression APIs.
// Decode only the packer's ASCII JSON, never data supplied by a subscription.
module.exports = function unpackList(encoded, size) {
  // Keep two padding bytes for peek() even on runtimes with native Base64.
  var input = new Uint8Array(encoded.length / 4 * 3 + 2);
  var count = 0, i;
  if (typeof input.setFromBase64 === "function") {
    count = input.setFromBase64(encoded).written;
  } else {
    var alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";
    var digits = new Uint8Array(128);
    for (i = 0; i < alphabet.length; i++) digits[alphabet.charCodeAt(i)] = i;
    var bits = 0, value = 0;
    for (i = 0; i < encoded.length && encoded[i] !== "="; i++) {
      value = (value << 6) | digits[encoded.charCodeAt(i)];
      bits += 6;
      if (bits >= 8) {
        bits -= 8;
        input[count++] = value >>> bits;
      }
    }
  }

  // RFC 1951 §3.1.1: fields are little endian, Huffman codes start at the high bit.
  var bit = 0;
  function peek() {
    var p = bit >>> 3;
    return (input[p] | input[p + 1] << 8 | input[p + 2] << 16) >>> (bit & 7);
  }
  function read(n) {
    var v = peek() & ((1 << n) - 1);
    bit += n;
    return v;
  }
  function table(widths) {
    var max = 0;
    for (var s = 0; s < widths.length; s++) if (widths[s] > max) max = widths[s];
    var entries = new Uint16Array(1 << max);
    var code = 0;
    for (var n = 1; n <= max; n++) {
      code <<= 1;
      for (s = 0; s < widths.length; s++) {
        if (widths[s] !== n) continue;
        var reversed = 0;
        for (var j = 0; j < n; j++) reversed = (reversed << 1) | ((code >>> j) & 1);
        code++;
        for (var k = reversed; k < entries.length; k += 1 << n) entries[k] = (s << 4) | n;
      }
    }
    return entries;
  }
  function symbol(entries) {
    var v = entries[peek() & (entries.length - 1)];
    if (!v) throw new Error("Invalid FlClash code");
    bit += v & 15;
    return v >>> 4;
  }

  var order = [16,17,18,0,8,7,9,6,10,5,11,4,12,3,13,2,14,1,15];
  var lengths = [3,4,5,6,7,8,9,10,11,13,15,17,19,23,27,31,35,43,51,59,67,83,99,115,131,163,195,227,258];
  var out = new Uint8Array(size);
  var pos = 0, last;
  do {
    last = read(1);
    var type = read(2);
    if (type === 0) {
      bit = (bit + 7) & ~7;
      var stored = read(16);
      if ((stored ^ read(16)) !== 65535) throw new Error("Invalid FlClash stored block");
      out.set(input.subarray(bit >>> 3, (bit >>> 3) + stored), pos);
      pos += stored;
      bit += stored * 8;
      continue;
    }
    var widths = [], literals;
    if (type === 1) {
      literals = 288;
      for (i = 0; i < 320; i++) widths.push(i < 144 ? 8 : i < 256 ? 9 : i < 280 ? 7 : i < 288 ? 8 : 5);
    } else if (type === 2) {
      literals = read(5) + 257;
      var distances = read(5) + 1;
      var numCodes = read(4) + 4;
      var codes = [];
      for (i = 0; i < numCodes; i++) codes[order[i]] = read(3);
      var runs = table(codes);
      while (widths.length < literals + distances) {
        var run = symbol(runs);
        if (run < 16) {
          widths.push(run);
        } else {
          var repeat = run === 16 ? 3 + read(2) : run === 17 ? 3 + read(3) : 11 + read(7);
          var width = run === 16 ? widths[widths.length - 1] : 0;
          while (repeat-- > 0) widths.push(width);
        }
      }
    } else {
      throw new Error("Invalid FlClash block");
    }
    var lit = table(widths.slice(0, literals));
    var dist = table(widths.slice(literals));
    var token;
    while ((token = symbol(lit)) !== 256) {
      if (token < 256) {
        out[pos++] = token;
      } else {
        var index = token - 257;
        var len = lengths[index] + (index >= 8 && index < 28 ? read((index >>> 2) - 1) : 0);
        var d = symbol(dist);
        var extra = (d >>> 1) - 1;
        var back = d < 4 ? d + 1 : 1 + ((2 + (d & 1)) << extra) + read(extra);
        if (back > pos || pos + len > size) throw new Error("Invalid FlClash back reference");
        while (len-- > 0) {
          out[pos] = out[pos - back];
          pos++;
        }
      }
    }
  } while (!last);
  if (pos !== size || Math.ceil(bit / 8) !== count) throw new Error("Incomplete FlClash list");
  var chunks = [];
  for (i = 0; i < size; i += 512) chunks.push(String.fromCharCode.apply(null, out.subarray(i, i + 512)));
  return JSON.parse(chunks.join("")).split("\n");
};

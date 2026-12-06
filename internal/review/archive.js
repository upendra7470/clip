// Store UTF-8 text files in an uncompressed ZIP. Clip limits batch size well
// below ZIP32's size and file-count limits.
function crc32(bytes) {
  let crc = 0xffffffff;
  for (const byte of bytes) {
    crc ^= byte;
    for (let bit = 0; bit < 8; bit++) {
      crc = (crc >>> 1) ^ (crc & 1 ? 0xedb88320 : 0);
    }
  }
  return (crc ^ 0xffffffff) >>> 0;
}

function zipText(files) {
  const encoder = new TextEncoder();
  const localParts = [];
  const directoryParts = [];
  let offset = 0;
  let directorySize = 0;
  for (const [filename, text] of files) {
    const name = encoder.encode(filename);
    const contents = encoder.encode(text);
    const checksum = crc32(contents);
    const local = new DataView(new ArrayBuffer(30));
    local.setUint32(0, 0x04034b50, true);
    local.setUint16(4, 20, true);
    local.setUint16(6, 0x0800, true);
    local.setUint16(12, 33, true);
    local.setUint32(14, checksum, true);
    local.setUint32(18, contents.length, true);
    local.setUint32(22, contents.length, true);
    local.setUint16(26, name.length, true);
    localParts.push(local.buffer, name, contents);

    const entry = new DataView(new ArrayBuffer(46));
    entry.setUint32(0, 0x02014b50, true);
    entry.setUint16(4, 20, true);
    entry.setUint16(6, 20, true);
    entry.setUint16(8, 0x0800, true);
    entry.setUint16(14, 33, true);
    entry.setUint32(16, checksum, true);
    entry.setUint32(20, contents.length, true);
    entry.setUint32(24, contents.length, true);
    entry.setUint16(28, name.length, true);
    entry.setUint32(42, offset, true);
    directoryParts.push(entry.buffer, name);
    offset += 30 + name.length + contents.length;
    directorySize += 46 + name.length;
  }
  const end = new DataView(new ArrayBuffer(22));
  end.setUint32(0, 0x06054b50, true);
  end.setUint16(8, files.size, true);
  end.setUint16(10, files.size, true);
  end.setUint32(12, directorySize, true);
  end.setUint32(16, offset, true);
  return new Blob([...localParts, ...directoryParts, end.buffer], {type: "application/zip"});
}

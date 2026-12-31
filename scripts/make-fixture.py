"""Generate tiny, synthetic media and long documents only for local smoke tests."""
import sys
import subprocess
from pathlib import Path

p = Path(sys.argv[1])
p.mkdir(parents=True, exist_ok=True)
(p / "sub").mkdir(exist_ok=True)
for i in (1, 2, 3, 10, 11, 20):
    subprocess.run(["ffmpeg", "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "color=c=0x4466bb:s=320x240:d=3", "-f", "lavfi", "-i", "anullsrc=r=44100:cl=mono", "-shortest", "-c:a", "aac", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-movflags", "+faststart", str(p/f"{i}.mp4")], check=True)
subprocess.run(["ffmpeg", "-hide_banner", "-loglevel", "error", "-f", "lavfi", "-i", "color=c=orange:s=320x480", "-frames:v", "1", str(p/"21.png")], check=True)
(p/"22.md").write_text("# Long document\n\n`inline`\n\n```python\n  print(\"你好 < & >\")\n\n    second = 2\n```\n\n```\n纯文本提示词\n  第二行\n```\n\n" + "\n\n".join(f"## Section {i}\n\n" + "A line of text to scroll through. "*20 for i in range(30)), encoding="utf-8")
(p/"23.txt").write_text("Hello short text", encoding="utf-8")
(p/"27.txt").write_text("\n".join(f"Long text line {i:03d} — selection across screens." for i in range(150)), encoding="utf-8")
(p/"24.html").write_text("<html><body><h1>HTML preview</h1>"+"<p>Scroll content</p>"*180+"</body></html>", encoding="utf-8")
(p/"25.bin").write_bytes(bytes([0,1,2,255]))
(p/"sub"/"1.txt").write_text("Nested", encoding="utf-8")
(p/"sub"/"2.txt").write_text("Nested second", encoding="utf-8")
(p/".secret").write_text("test hidden", encoding="utf-8")
(p/"hidden-link.txt").symlink_to(".secret")
objects = ["<< /Type /Catalog /Pages 2 0 R >>", "<< /Type /Pages /Kids [3 0 R 5 0 R 7 0 R] /Count 3 >>"]
for n in range(3):
    content=f"BT /F1 28 Tf 60 760 Td (Page {n+1}) Tj ET"
    objects.extend([f"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /Font << /F1 << /Type /Font /Subtype /Type1 /BaseFont /Helvetica >> >> >> /Contents {4+n*2} 0 R >>", f"<< /Length {len(content)} >>\nstream\n{content}\nendstream"])
pdf=b"%PDF-1.4\n"
offsets=[0]
for i,obj in enumerate(objects,1):
    offsets.append(len(pdf));pdf+=f"{i} 0 obj\n{obj}\nendobj\n".encode()
xref=len(pdf)
pdf+=f"xref\n0 {len(offsets)}\n0000000000 65535 f \n".encode()+b"".join(f"{o:010d} 00000 n \n".encode() for o in offsets[1:])+f"trailer\n<< /Size {len(offsets)} /Root 1 0 R >>\nstartxref\n{xref}\n%%EOF\n".encode()
(p/"26.pdf").write_bytes(pdf)

Portfolio downloads

These files are part of the read-only portfolio image:

  cv.pdf       Curriculum vitae (PDF)
  cv.md        Curriculum vitae (Markdown)
  portrait.jpg Portrait photo (JPEG)

Run these commands in a terminal on your device.
Replace HOST and PORT with the SSH host and port shown
on the portfolio page. Use port 22 if none is shown.

  scp -P PORT HOST:/assets/cv.pdf .
  scp -P PORT HOST:/assets/portrait.jpg .

To read the Markdown CV in the guest, run:

  cat ~/assets/cv.md

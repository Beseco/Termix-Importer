"""Application entry point — run with: python -m termix_importer.app"""

import sys
import os

sys.path.insert(0, os.path.join(os.path.dirname(__file__), ".."))

from termix_importer.gui.main_window import MainWindow


def main():
    app = MainWindow()
    app.mainloop()


if __name__ == "__main__":
    main()

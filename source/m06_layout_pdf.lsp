; CAD Drawing Repair Pro / AutoCAD 2014 / M06 - Interactive Layout PDF TEST
; This LISP requires the FULL AutoCAD graphical session (ActiveX), NOT AcCoreConsole.
; Loads without writing DWG files. Only paper layouts that already use
; "DWG To PDF.pc3" are eligible. Do NOT auto-detect page size or scale.
; Command: CDRP_PLOT_LAYOUTS
(vl-load-com)

(defun cdrp14:safe-file (s / i c result)
  (setq i 1 result "")
  (while (<= i (strlen s))
    (setq c (substr s i 1))
    (setq result (strcat result
      (if (or (vl-string-search c "<>:/\\|?*\"") (< (ascii c) 32)) "_" c)))
    (setq i (1+ i)))
  result)

(defun cdrp14:is-pdf (p / f head)
  (if (and (vl-file-size p) (> (vl-file-size p) 500))
    (progn
      (setq f (open p "r"))
      (if f
        (progn (setq head (read-line f)) (close f)
               (and head (= (substr head 1 5) "%PDF-")))
        nil))
    nil))

(defun c:CDRP_PLOT_LAYOUTS (/ *error* acad doc plot folder oldbg oldtab
                              layouts lay tab dst n ok skipped failures
                              config result f all)
  (defun *error* (msg)
    (if oldtab (vl-catch-all-apply 'setvar (list "CTAB" oldtab)))
    (if oldbg (vl-catch-all-apply 'setvar (list "BACKGROUNDPLOT" oldbg)))
    (if msg (princ (strcat "\n[CDRP M06] ERROR: " msg)))
    (princ))
  (setq folder (getstring T "\nOutput folder for PDF layouts (must exist): "))
  (cond
    ((or (= folder "") (not (vl-file-directory-p folder)))
     (princ "\n[CDRP M06] Cancelled: output folder missing."))
    (T
     (setq acad (vlax-get-acad-object) doc (vla-get-ActiveDocument acad)
           plot (vla-get-Plot doc)
           oldbg (getvar "BACKGROUNDPLOT")
           oldtab (getvar "CTAB")
           folder (vl-string-right-trim "\\/" folder)
           n 0 skipped 0 failures 0 all nil)
     (vlax-for lay (vla-get-Layouts doc)
       (if (/= (strcase (vla-get-Name lay)) "MODEL")
         (setq all (cons lay all))))
     (setq all (vl-sort all
       '(lambda (a b) (< (vla-get-TabOrder a) (vla-get-TabOrder b)))))
     (setvar "BACKGROUNDPLOT" 0)
     (foreach lay all
       (setq tab (vla-get-Name lay)
             config (strcase (vla-get-ConfigName lay))
             dst (strcat folder "\\"
                   (cdrp14:safe-file (vl-filename-base (getvar "DWGNAME")))
                   "_" (cdrp14:safe-file tab) ".pdf"))
       (cond
         ((not (wcmatch config "*DWG TO PDF.PC3"))
          (setq skipped (1+ skipped))
          (princ (strcat "\n[SKIP] " tab " - layout is not set to DWG To PDF.pc3")))
         ((findfile dst)
          (setq skipped (1+ skipped))
          (princ (strcat "\n[SKIP] " tab " - PDF already exists")))
         (T
          (setq result (vl-catch-all-apply 'setvar (list "CTAB" tab)))
          (if (vl-catch-all-error-p result)
            (progn (setq failures (1+ failures))
                   (princ (strcat "\n[FAIL] Cannot activate " tab)))
            (progn
              (setq result (vl-catch-all-apply 'vla-PlotToFile (list plot dst)))
              (if (and (not (vl-catch-all-error-p result))
                       (not (eq result :vlax-false))
                       (cdrp14:is-pdf dst))
                (progn (setq n (1+ n)) (princ (strcat "\n[PDF] " dst)))
                (progn (setq failures (1+ failures))
                       (princ (strcat "\n[FAIL] PDF plot result unverified for " tab)))))))))
     (vl-catch-all-apply 'setvar (list "CTAB" oldtab))
     (vl-catch-all-apply 'setvar (list "BACKGROUNDPLOT" oldbg))
     (princ (strcat "\n[CDRP M06] PDFs=" (itoa n)
                   " skipped=" (itoa skipped) " failed=" (itoa failures)))
     (princ "\nBefore printing for construction, open PDFs and verify frames, fonts, orientation and scale.")
    ))
  (princ))

(princ "\nCDRP M06 AutoCAD 2014 layout PDF TEST loaded. Command: CDRP_PLOT_LAYOUTS")
(princ)
